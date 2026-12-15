package viya

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ErrListIncomplete reports that a collection listing could not be verified as
// complete. Items yielded before the error are still valid, but callers must
// treat the listing as partial.
var ErrListIncomplete = errors.New("viya: collection listing incomplete")

// IncompleteListError describes why ListAll could not confirm a complete
// listing. Use errors.Is(err, ErrListIncomplete) to detect partial results.
type IncompleteListError struct {
	ItemsRead int
	Reason    string
	Err       error
}

// Error returns a short description of the incomplete listing.
func (e *IncompleteListError) Error() string {
	if e == nil {
		return "viya: collection listing incomplete"
	}
	if e.Reason == "" {
		if e.Err != nil {
			return fmt.Sprintf("viya: collection listing incomplete after %d items: %v", e.ItemsRead, e.Err)
		}
		return fmt.Sprintf("viya: collection listing incomplete after %d items", e.ItemsRead)
	}
	if e.Err != nil {
		return fmt.Sprintf("viya: collection listing incomplete after %d items: %s: %v", e.ItemsRead, e.Reason, e.Err)
	}
	return fmt.Sprintf("viya: collection listing incomplete after %d items: %s", e.ItemsRead, e.Reason)
}

// Unwrap returns the underlying cause, if any.
func (e *IncompleteListError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Is makes IncompleteListError match ErrListIncomplete.
func (e *IncompleteListError) Is(target error) bool {
	return target == ErrListIncomplete
}

type listPageWire[T any] struct {
	ListResponse[T]
	countPresent bool
	count        int
	startPresent bool
	start        int
	limitPresent bool
	limit        int
}

func (p *listPageWire[T]) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &p.ListResponse); err != nil {
		return err
	}
	var raw struct {
		Count json.RawMessage `json:"count"`
		Start json.RawMessage `json:"start"`
		Limit json.RawMessage `json:"limit"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	p.count, p.countPresent = parseJSONInt(raw.Count)
	p.start, p.startPresent = parseJSONInt(raw.Start)
	p.limit, p.limitPresent = parseJSONInt(raw.Limit)
	return nil
}

func parseJSONInt(raw json.RawMessage) (int, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, false
	}
	var value int
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, false
	}
	return value, true
}

// ListAll iterates over a SAS Viya collection, following paging until the
// collection is exhausted.
//
// path is the collection endpoint, for example "/batch/jobs". T is the item
// type, so callers name it explicitly:
//
//	for job, err := range ListAll[BatchJob](ctx, client, "/batch/jobs", ListOptions{Limit: 100}) {
//		...
//	}
//
// ListAll follows a trusted same-origin next link when present. Otherwise it
// checks count, start, limit, short/empty pages, duplicate pages, and no
// progress. If completeness cannot be confirmed after yielding some items, it
// yields an error matching ErrListIncomplete instead of ending successfully.
// Callers that stop early simply break out of the loop.
func ListAll[T any](ctx context.Context, c *Client, path string, opts ListOptions) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		paging := opts
		currentURL, _ := c.Resolve(path)
		var nextLink *url.URL
		visited := make(map[string]bool)
		itemsRead := 0
		lastFingerprint := ""
		pageNumber := 0

		yieldIncomplete := func(reason string, cause error) {
			var zero T
			yield(zero, &IncompleteListError{ItemsRead: itemsRead, Reason: reason, Err: cause})
		}

		for {
			if err := ctx.Err(); err != nil {
				var zero T
				yield(zero, err)
				return
			}

			requestPath := path
			var query map[string]string
			requestStart := paging.Start
			requestLimit := paging.Limit
			requestKey := fmt.Sprintf("%s|start=%d|limit=%d", path, paging.Start, paging.Limit)

			if nextLink != nil {
				requestPath = nextLink.String()
				requestKey = nextLink.String()
				if linkStart, ok := intQueryValue(nextLink, "start"); ok {
					requestStart = linkStart
					paging.Start = linkStart
				}
				if linkLimit, ok := intQueryValue(nextLink, "limit"); ok {
					requestLimit = linkLimit
					paging.Limit = linkLimit
				}
				if visited[requestKey] {
					yieldIncomplete("next link repeated a previously visited page", nil)
					return
				}
			} else {
				query = listQuery(paging)
			}
			if visited[requestKey] {
				yieldIncomplete("pagination did not advance to a new page", nil)
				return
			}
			visited[requestKey] = true

			var wire listPageWire[T]
			_, err := c.do(ctx, "ListAll", apiCall{
				method: http.MethodGet,
				path:   requestPath,
				accept: AcceptCollection,
				query:  query,
				result: &wire,
			})
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			page := wire.ListResponse
			pageNumber++

			responseStart := requestStart
			if wire.startPresent {
				if wire.start != requestStart {
					yieldIncomplete(fmt.Sprintf("response start %d does not match requested start %d", wire.start, requestStart), nil)
					return
				}
				responseStart = wire.start
			}
			if wire.countPresent && wire.count < 0 {
				yieldIncomplete("response reported a negative count", nil)
				return
			}
			if wire.limitPresent && wire.limit < 0 {
				yieldIncomplete("response reported a negative limit", nil)
				return
			}
			effectiveLimit := requestLimit
			if wire.limitPresent && wire.limit > 0 {
				effectiveLimit = wire.limit
				paging.Limit = wire.limit
			}

			if len(page.Items) > 0 {
				fingerprint := collectionPageFingerprint(page.Items)
				if pageNumber > 1 && fingerprint == lastFingerprint {
					yieldIncomplete("server returned a duplicate page without making progress", nil)
					return
				}
				lastFingerprint = fingerprint
			}

			for _, item := range page.Items {
				if err := ctx.Err(); err != nil {
					var zero T
					yield(zero, err)
					return
				}
				if !yield(item, nil) {
					return
				}
				itemsRead++
			}

			next, linkErr := collectionNextLink(c, currentURL, page.Links)
			if linkErr != nil {
				yieldIncomplete("invalid next link", linkErr)
				return
			}

			// Determine the next request or confirm completion.
			if wire.countPresent {
				consumed := responseStart + len(page.Items)
				if consumed > wire.count {
					yieldIncomplete(fmt.Sprintf("response produced %d items, exceeding reported count %d", consumed, wire.count), nil)
					return
				}
				if consumed == wire.count {
					return
				}
				// count says more items remain.
				if len(page.Items) == 0 {
					if next != nil {
						if !prepareNextLink(next, responseStart, &paging) {
							yieldIncomplete("empty page next link did not advance", nil)
							return
						}
						nextLink = next
						if currentURL == nil {
							currentURL, _ = c.Resolve(path)
						}
						currentURL = resolvedCopy(next)
						continue
					}
					yieldIncomplete(fmt.Sprintf("empty page at offset %d before reported count %d", responseStart, wire.count), nil)
					return
				}
				if next != nil {
					if !prepareNextLink(next, responseStart, &paging) {
						yieldIncomplete("next link did not advance past the current page", nil)
						return
					}
					nextLink = next
					if currentURL == nil {
						currentURL, _ = c.Resolve(path)
					}
					currentURL = resolvedCopy(next)
					continue
				}
				nextStart := responseStart + len(page.Items)
				if nextStart <= responseStart {
					yieldIncomplete("pagination made no progress", nil)
					return
				}
				paging.Start = nextStart
				if effectiveLimit > 0 {
					paging.Limit = effectiveLimit
				}
				nextLink = nil
				continue
			}

			// Count was not supplied.
			if len(page.Items) == 0 {
				if next != nil {
					if !prepareNextLink(next, responseStart, &paging) {
						yieldIncomplete("empty page next link did not advance", nil)
						return
					}
					nextLink = next
					if currentURL == nil {
						currentURL, _ = c.Resolve(path)
					}
					currentURL = resolvedCopy(next)
					continue
				}
				return
			}
			if next != nil {
				if !prepareNextLink(next, responseStart, &paging) {
					yieldIncomplete("next link did not advance past the current page", nil)
					return
				}
				nextLink = next
				if currentURL == nil {
					currentURL, _ = c.Resolve(path)
				}
				currentURL = resolvedCopy(next)
				continue
			}
			if effectiveLimit > 0 && len(page.Items) >= effectiveLimit {
				nextStart := responseStart + len(page.Items)
				if nextStart <= responseStart {
					yieldIncomplete("pagination made no progress", nil)
					return
				}
				paging.Start = nextStart
				paging.Limit = effectiveLimit
				nextLink = nil
				continue
			}
			yieldIncomplete("short page without a reported count or trusted next link", nil)
			return
		}
	}
}

func intQueryValue(u *url.URL, key string) (int, bool) {
	values, ok := u.Query()[key]
	if !ok || len(values) == 0 {
		return 0, false
	}
	value, err := strconv.Atoi(values[len(values)-1])
	if err != nil {
		return 0, false
	}
	return value, true
}

func collectionPageFingerprint[T any](items []T) string {
	data, err := json.Marshal(items)
	if err != nil {
		return fmt.Sprintf("%#v", items)
	}
	sum := sha256.Sum256(data)
	return string(sum[:])
}

func collectionNextLink(c *Client, current *url.URL, links []Link) (*url.URL, error) {
	for _, link := range links {
		if !strings.EqualFold(strings.TrimSpace(link.Rel), "next") {
			continue
		}
		href := strings.TrimSpace(link.Href)
		if href == "" {
			href = strings.TrimSpace(link.URI)
		}
		if href == "" {
			return nil, fmt.Errorf("%w: next link has no href or uri", ErrUnsafeLink)
		}
		if method := strings.TrimSpace(link.Method); method != "" && !strings.EqualFold(method, http.MethodGet) {
			return nil, fmt.Errorf("%w: next link method %q", ErrUnsafeLink, method)
		}
		if strings.HasPrefix(href, "?") || (!strings.Contains(href, ":") && !strings.HasPrefix(href, "/")) {
			if current == nil {
				return nil, fmt.Errorf("%w: cannot resolve relative next link", ErrUnsafeLink)
			}
			ref, err := url.Parse(href)
			if err != nil {
				return nil, fmt.Errorf("parse next link: %w", err)
			}
			if ref.User != nil {
				return nil, fmt.Errorf("%w: user info is not allowed", ErrUnsafeLink)
			}
			abs := current.ResolveReference(ref)
			return c.Resolve(abs.String())
		}
		return c.Resolve(href)
	}
	return nil, nil
}

func prepareNextLink(next *url.URL, currentStart int, paging *ListOptions) bool {
	if nextStart, ok := intQueryValue(next, "start"); ok {
		if nextStart <= currentStart {
			return false
		}
		paging.Start = nextStart
		return true
	}
	// Without an explicit start parameter, require the link URI to differ from
	// the current page; the loop also tracks visited URLs.
	paging.Start = currentStart
	return true
}

func resolvedCopy(u *url.URL) *url.URL {
	if u == nil {
		return nil
	}
	copied := *u
	return &copied
}
