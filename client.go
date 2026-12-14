package aeo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// WellKnownPath is the canonical well-known URL path for AEO declarations.
const WellKnownPath = "/.well-known/aeo.json"

// AcceptHeader is the value the SDK sends in the HTTP Accept header.
const AcceptHeader = "application/aeo+json, application/json"

// DefaultTimeout is the HTTP timeout used by the default client.
const DefaultTimeout = 10 * time.Second

// DefaultMaxBodyBytes caps the response body FetchWellKnown reads when
// Client.MaxBodyBytes is zero. The spec sets no size limit; this is a guard
// against unbounded reads. The canonical examples are under 4 KiB.
const DefaultMaxBodyBytes int64 = 1 << 20

// ErrResponseTooLarge is returned (wrapped) when a response body exceeds the
// client's size cap.
var ErrResponseTooLarge = errors.New("aeo: response body exceeds size limit")

// ErrRedirectRejected is returned (wrapped) when an origin answers with a
// redirect the spec does not let a consumer follow: more than one redirect,
// a status other than 301 or 302, or a target on a different origin
// (SPEC.md section 3.2).
var ErrRedirectRejected = errors.New("aeo: redirect rejected")

// WellKnownURL returns the canonical well-known URL for the given origin.
// For an absolute URL, only the scheme and host (with port) are kept, so the
// declaration is always looked up at the root of the origin as RFC 8615
// requires; any userinfo, path, query or fragment is dropped. Other input keeps the
// earlier behavior: trailing slashes are stripped and the path is appended.
func WellKnownURL(origin string) string {
	if u, err := url.Parse(origin); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host + WellKnownPath
	}
	return strings.TrimRight(origin, "/") + WellKnownPath
}

// Client is a configurable HTTP fetcher for AEO declarations.
type Client struct {
	// HTTPClient sends the request. Nil means a client with DefaultTimeout.
	// FetchWellKnown applies the spec's redirect rule on top of any
	// CheckRedirect set here: the SDK check runs first, then this one.
	HTTPClient *http.Client

	// MaxBodyBytes caps the response body size. Zero means
	// DefaultMaxBodyBytes; a negative value or math.MaxInt64 disables the
	// cap.
	MaxBodyBytes int64
}

// DefaultClient returns a Client with a sensible default timeout.
func DefaultClient() *Client {
	return &Client{HTTPClient: &http.Client{Timeout: DefaultTimeout}}
}

// FetchWellKnown fetches and parses the AEO declaration at origin's
// well-known URL using the package-level default client.
func FetchWellKnown(origin string) (*Document, error) {
	return DefaultClient().FetchWellKnown(context.Background(), origin)
}

// FetchWellKnown fetches and parses the AEO declaration at origin's
// well-known URL using this client.
func (c *Client) FetchWellKnown(ctx context.Context, origin string) (*Document, error) {
	wellKnown := WellKnownURL(origin)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wellKnown, nil)
	if err != nil {
		return nil, fmt.Errorf("aeo: build request: %w", err)
	}
	req.Header.Set("Accept", AcceptHeader)

	var httpClient http.Client
	if c.HTTPClient != nil {
		httpClient = *c.HTTPClient // shallow copy so the caller's client is not modified
	} else {
		httpClient.Timeout = DefaultTimeout
	}
	httpClient.CheckRedirect = specRedirectPolicy(httpClient.CheckRedirect)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("aeo: fetch %s: %w", wellKnown, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPStatusError{Status: resp.StatusCode, URL: wellKnown}
	}

	limit := c.MaxBodyBytes
	if limit == 0 {
		limit = DefaultMaxBodyBytes
	}
	if limit == math.MaxInt64 {
		limit = -1 // limit+1 would overflow; no body can reach this size anyway
	}
	var reader io.Reader = resp.Body
	if limit > 0 {
		reader = io.LimitReader(resp.Body, limit+1)
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("aeo: read response: %w", err)
	}
	if limit > 0 && int64(len(body)) > limit {
		return nil, fmt.Errorf("%w: more than %d bytes from %s", ErrResponseTooLarge, limit, wellKnown)
	}

	return parseDocument(body)
}

// specRedirectPolicy enforces SPEC.md section 3.2: a consumer may follow a
// single 301 or 302 redirect to the same origin and must not follow
// cross-origin redirects. next, if non-nil, runs after the SDK check passes.
func specRedirectPolicy(next func(*http.Request, []*http.Request) error) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) > 1 {
			return fmt.Errorf("%w: more than one redirect from %s", ErrRedirectRejected, via[0].URL)
		}
		if req.Response != nil {
			if code := req.Response.StatusCode; code != http.StatusMovedPermanently && code != http.StatusFound {
				return fmt.Errorf("%w: HTTP %d is not 301 or 302", ErrRedirectRejected, code)
			}
		}
		if !sameOrigin(via[0].URL, req.URL) {
			return fmt.Errorf("%w: %s is not on the origin of %s", ErrRedirectRejected, req.URL, via[0].URL)
		}
		if next != nil {
			return next(req, via)
		}
		return nil
	}
}

// sameOrigin compares scheme, host and port, filling in default ports.
func sameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) &&
		strings.EqualFold(a.Hostname(), b.Hostname()) &&
		effectivePort(a) == effectivePort(b)
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return "443"
	case "http":
		return "80"
	}
	return ""
}

// HTTPStatusError is returned when an origin responds with a non-2xx status.
type HTTPStatusError struct {
	Status int
	URL    string
}

// Error implements the error interface.
func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("aeo: fetch failed: HTTP %d from %s", e.Status, e.URL)
}

// IsHTTPStatusError reports whether the error is an HTTPStatusError.
func IsHTTPStatusError(err error) bool {
	var target *HTTPStatusError
	return errors.As(err, &target)
}
