package viya

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Resolve resolves a server-provided hypermedia link against the client's base
// URL. Cross-origin links and links with user info are rejected so a bearer
// token is never sent outside the configured Viya deployment.
func (c *Client) Resolve(href string) (*url.URL, error) {
	href = strings.TrimSpace(href)
	if href == "" {
		return nil, fmt.Errorf("%w: empty href", ErrUnsafeLink)
	}

	base, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("viya: parse base URL: %w", err)
	}
	reference, err := url.Parse(href)
	if err != nil {
		return nil, fmt.Errorf("viya: parse hypermedia link: %w", err)
	}
	if reference.User != nil {
		return nil, fmt.Errorf("%w: user info is not allowed", ErrUnsafeLink)
	}
	// Host can be present without a scheme for scheme-relative links such as
	// //evil.example/log. Validate the origin in that case too.
	if reference.Host != "" {
		if !strings.EqualFold(reference.Host, base.Host) {
			return nil, fmt.Errorf("%w: cross-origin link", ErrUnsafeLink)
		}
		if reference.Scheme != "" && !strings.EqualFold(reference.Scheme, base.Scheme) {
			return nil, fmt.Errorf("%w: scheme mismatch", ErrUnsafeLink)
		}
		if reference.Scheme == "" {
			reference.Scheme = base.Scheme
		}
		return reference, nil
	}
	if reference.Scheme != "" {
		return nil, fmt.Errorf("%w: unsupported link scheme", ErrUnsafeLink)
	}

	// Absolute-path links are rooted at the origin, not at any deployment
	// prefix in the base URL. Reattach the base path while preserving escaped
	// separators such as %2F.
	if strings.HasPrefix(reference.EscapedPath(), "/") {
		escaped := strings.TrimSuffix(base.EscapedPath(), "/") + reference.EscapedPath()
		decoded, err := url.PathUnescape(escaped)
		if err != nil {
			return nil, fmt.Errorf("viya: decode hypermedia path: %w", err)
		}
		reference.Path = decoded
		reference.RawPath = escaped
	}

	resolveBase := *base
	if !strings.HasSuffix(resolveBase.Path, "/") {
		resolveBase.Path += "/"
	}
	return resolveBase.ResolveReference(reference), nil
}

func allowedLinkMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodGet,
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
		http.MethodHead:
		return true
	default:
		return false
	}
}
