package viya

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/dingdayu/go-viya/internal/rest"
)

// Content integrity sentinels report why a content response is not a complete
// representation of the requested resource.
var (
	// ErrContentTooLarge reports that a body exceeded the caller's local byte
	// limit. The response may contain more bytes than were returned.
	ErrContentTooLarge = errors.New("viya: content exceeds local byte limit")
	// ErrContentTruncated reports that the response ended before the length
	// advertised by the server was received.
	ErrContentTruncated = errors.New("viya: content response is truncated")
	// ErrUnexpectedPartialContent reports a 206 response or Content-Range on a
	// request that did not ask for a byte range.
	ErrUnexpectedPartialContent = errors.New("viya: unexpected partial content response")
	// ErrUnexpectedContent reports a response that cannot be the requested
	// content, such as an unexpected status or an error/login document.
	ErrUnexpectedContent = errors.New("viya: unexpected response content")
	// ErrUnsupported reports that the current service or API version does not
	// support the requested operation. It matches HTTP 405, 406, 415, and 501.
	ErrUnsupported = errors.New("viya: operation not supported by this deployment")
)

// ContentIntegrity describes whether a content read is complete.
type ContentIntegrity string

const (
	// ContentComplete means the entire body was read and verified.
	ContentComplete ContentIntegrity = "complete"
	// ContentPartial means only part of the body was returned or read.
	ContentPartial ContentIntegrity = "partial"
)

// ContentInfo describes the wire metadata and completeness of one content read.
type ContentInfo struct {
	ContentType   string
	ContentLength int64 // -1 when the server did not supply a valid length
	BytesRead     int64
	ContentRange  string
	ETag          string
	StatusCode    int
	Complete      bool
	Integrity     ContentIntegrity
}

// readBoundedContent reads at most maxBytes from a successful content response,
// rejecting unsolicited partial responses, truncation, and over-limit bodies.
// The caller keeps ownership of the logical response; this helper closes Body.
func readBoundedContent(resp *rest.Response, maxBytes int64) ([]byte, ContentInfo, error) {
	info := ContentInfo{
		ContentType:   resp.Header().Get("Content-Type"),
		ContentLength: parseContentLength(resp.Header().Get("Content-Length")),
		ContentRange:  resp.Header().Get("Content-Range"),
		ETag:          resp.Header().Get("ETag"),
		StatusCode:    resp.StatusCode(),
		Integrity:     ContentPartial,
	}
	defer resp.Body.Close()

	if resp.StatusCode() == http.StatusPartialContent || len(resp.Header().Values("Content-Range")) != 0 {
		return nil, info, fmt.Errorf("%w: HTTP %d Content-Range %q", ErrUnexpectedPartialContent, resp.StatusCode(), info.ContentRange)
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, info, fmt.Errorf("%w: HTTP %d", ErrUnexpectedContent, resp.StatusCode())
	}
	if maxBytes <= 0 {
		return nil, info, &InvalidParameterError{Parameter: "maxBytes", Reason: "must be greater than zero"}
	}
	if info.ContentLength >= 0 && info.ContentLength > maxBytes {
		return nil, info, fmt.Errorf("%w: response length %d exceeds limit %d", ErrContentTooLarge, info.ContentLength, maxBytes)
	}

	reader := io.Reader(resp.Body)
	if maxBytes < math.MaxInt64 {
		reader = io.LimitReader(resp.Body, maxBytes+1)
	}
	body, readErr := io.ReadAll(reader)
	info.BytesRead = int64(len(body))
	if readErr != nil {
		switch {
		case errors.Is(readErr, context.Canceled), errors.Is(readErr, context.DeadlineExceeded):
			return nil, info, readErr
		case errors.Is(readErr, io.ErrUnexpectedEOF):
			return nil, info, fmt.Errorf("%w: %w", ErrContentTruncated, readErr)
		default:
			return nil, info, fmt.Errorf("failed to read content: %w", readErr)
		}
	}
	if int64(len(body)) > maxBytes {
		info.BytesRead = int64(len(body))
		return nil, info, fmt.Errorf("%w: more than %d bytes", ErrContentTooLarge, maxBytes)
	}
	if info.ContentLength >= 0 && int64(len(body)) != info.ContentLength {
		return nil, info, fmt.Errorf("%w: received %d of %d bytes", ErrContentTruncated, len(body), info.ContentLength)
	}

	info.Complete = true
	info.Integrity = ContentComplete
	return body, info, nil
}

// streamBoundedContent copies at most maxBytes from a successful content
// response into w and returns wire metadata plus the number of bytes written.
// On any error the caller must treat result.Complete as false. It closes Body.
func streamBoundedContent(resp *rest.Response, w io.Writer, maxBytes int64) (ContentInfo, int64, error) {
	info := ContentInfo{
		ContentType:   resp.Header().Get("Content-Type"),
		ContentLength: parseContentLength(resp.Header().Get("Content-Length")),
		ContentRange:  resp.Header().Get("Content-Range"),
		ETag:          resp.Header().Get("ETag"),
		StatusCode:    resp.StatusCode(),
		Integrity:     ContentPartial,
	}
	defer resp.Body.Close()

	if resp.StatusCode() == http.StatusPartialContent || len(resp.Header().Values("Content-Range")) != 0 {
		return info, 0, fmt.Errorf("%w: HTTP %d Content-Range %q", ErrUnexpectedPartialContent, resp.StatusCode(), info.ContentRange)
	}
	if resp.StatusCode() != http.StatusOK {
		return info, 0, fmt.Errorf("%w: HTTP %d", ErrUnexpectedContent, resp.StatusCode())
	}
	if maxBytes <= 0 {
		return info, 0, &InvalidParameterError{Parameter: "maxBytes", Reason: "must be greater than zero"}
	}
	if info.ContentLength >= 0 && info.ContentLength > maxBytes {
		return info, 0, fmt.Errorf("%w: response length %d exceeds limit %d", ErrContentTooLarge, info.ContentLength, maxBytes)
	}

	buf := make([]byte, 32*1024)
	var written int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			info.BytesRead += int64(n)
			remaining := maxBytes - written
			if int64(n) > remaining {
				if remaining > 0 {
					nWritten, writeErr := w.Write(buf[:remaining])
					written += int64(nWritten)
					if writeErr != nil {
						return info, written, fmt.Errorf("failed to write content: %w", writeErr)
					}
					if nWritten != int(remaining) {
						return info, written, fmt.Errorf("failed to write content: %w", io.ErrShortWrite)
					}
				}
				return info, written, fmt.Errorf("%w: more than %d bytes", ErrContentTooLarge, maxBytes)
			}
			nWritten, writeErr := w.Write(buf[:n])
			written += int64(nWritten)
			if writeErr != nil {
				return info, written, fmt.Errorf("failed to write content: %w", writeErr)
			}
			if nWritten != n {
				return info, written, fmt.Errorf("failed to write content: %w", io.ErrShortWrite)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			switch {
			case errors.Is(readErr, context.Canceled), errors.Is(readErr, context.DeadlineExceeded):
				return info, written, readErr
			case errors.Is(readErr, io.ErrUnexpectedEOF):
				return info, written, fmt.Errorf("%w: %w", ErrContentTruncated, readErr)
			default:
				return info, written, fmt.Errorf("failed to read content: %w", readErr)
			}
		}
	}
	if info.ContentLength >= 0 && written != info.ContentLength {
		return info, written, fmt.Errorf("%w: received %d of %d bytes", ErrContentTruncated, written, info.ContentLength)
	}
	info.BytesRead = written
	info.Complete = true
	info.Integrity = ContentComplete
	return info, written, nil
}

func parseContentLength(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return -1
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed < 0 {
		return -1
	}
	return parsed
}

func isHTMLMediaType(contentType string) bool {
	contentType = strings.TrimSpace(contentType)
	if contentType == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	}
	mediaType = strings.ToLower(mediaType)
	return mediaType == "text/html" || mediaType == "application/xhtml+xml"
}

func looksLikeHTMLBody(body []byte) bool {
	trimmed := strings.ToLower(strings.TrimSpace(string(body)))
	return strings.HasPrefix(trimmed, "<!doctype html") || strings.HasPrefix(trimmed, "<html")
}
