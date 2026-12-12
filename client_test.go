package aeo

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWellKnownURL_StripsTrailingSlashes(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://example.com", "https://example.com/.well-known/aeo.json"},
		{"https://example.com/", "https://example.com/.well-known/aeo.json"},
		{"https://example.com///", "https://example.com/.well-known/aeo.json"},
	}
	for _, c := range cases {
		if got := WellKnownURL(c.in); got != c.want {
			t.Errorf("WellKnownURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFetchWellKnown_HappyPath(t *testing.T) {
	body := `{
        "aeo_version": "0.1",
        "entity": {
            "id": "https://example.com/#org",
            "type": "Organization",
            "name": "Example Org",
            "canonical_url": "https://example.com/"
        },
        "authority": { "primary_sources": ["https://example.com/"] },
        "claims": [
            { "id": "tagline", "predicate": "description", "value": "test", "confidence": "high" }
        ]
    }`
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/aeo.json", func(w http.ResponseWriter, r *http.Request) {
		if accept := r.Header.Get("Accept"); accept != AcceptHeader {
			t.Errorf("Accept = %q, want %q", accept, AcceptHeader)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := DefaultClient().FetchWellKnown(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("FetchWellKnown: %v", err)
	}
	if doc.Entity.Name != "Example Org" {
		t.Errorf("name = %q, want %q", doc.Entity.Name, "Example Org")
	}
}

func TestFetchWellKnown_404(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/aeo.json", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	_, err := DefaultClient().FetchWellKnown(context.Background(), srv.URL)
	if err == nil {
		t.Fatal("expected error for 404, got nil")
	}
	if !IsHTTPStatusError(err) {
		t.Errorf("expected HTTPStatusError, got %T: %v", err, err)
	}
}

const minimalDoc = `{
    "aeo_version": "0.1",
    "entity": {
        "id": "https://example.com/#org",
        "type": "Organization",
        "name": "Example Org",
        "canonical_url": "https://example.com/"
    },
    "authority": { "primary_sources": ["https://example.com/"] },
    "claims": [ { "id": "tagline", "predicate": "description", "value": "test" } ]
}`

func serveDoc(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/aeo+json")
	_, _ = w.Write([]byte(minimalDoc))
}

func TestWellKnownURL_UsesOriginRoot(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://example.com/blog/", "https://example.com/.well-known/aeo.json"},
		{"https://example.com:8443/a?b=c#d", "https://example.com:8443/.well-known/aeo.json"},
		{"HTTPS://Example.com", "https://Example.com/.well-known/aeo.json"},
		{"https://user:secret@example.com/", "https://example.com/.well-known/aeo.json"}, // userinfo dropped
		{"example.com", "example.com/.well-known/aeo.json"},                              // not absolute: earlier behavior kept
	}
	for _, c := range cases {
		if got := WellKnownURL(c.in); got != c.want {
			t.Errorf("WellKnownURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFetchWellKnown_SameOriginRedirect(t *testing.T) {
	for _, code := range []int{http.StatusMovedPermanently, http.StatusFound} {
		mux := http.NewServeMux()
		mux.HandleFunc("/.well-known/aeo.json", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/canonical/aeo.json", code)
		})
		mux.HandleFunc("/canonical/aeo.json", serveDoc)
		srv := httptest.NewServer(mux)
		doc, err := DefaultClient().FetchWellKnown(context.Background(), srv.URL)
		srv.Close()
		if err != nil {
			t.Fatalf("HTTP %d same-origin redirect: %v", code, err)
		}
		if doc.Entity.Name != "Example Org" {
			t.Errorf("name = %q", doc.Entity.Name)
		}
	}
}

func TestFetchWellKnown_RejectsCrossOriginRedirect(t *testing.T) {
	var otherHit bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		otherHit = true
		serveDoc(w, r)
	}))
	defer other.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/aeo.json", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/.well-known/aeo.json", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	_, err := DefaultClient().FetchWellKnown(context.Background(), srv.URL)
	if !errors.Is(err, ErrRedirectRejected) {
		t.Fatalf("want ErrRedirectRejected, got %v", err)
	}
	if otherHit {
		t.Error("the cross-origin target was requested")
	}
}

func TestFetchWellKnown_RejectsSecondRedirectAndOtherCodes(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/aeo.json", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/hop1", http.StatusFound)
	})
	mux.HandleFunc("/hop1", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/hop2", http.StatusFound)
	})
	mux.HandleFunc("/hop2", serveDoc)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if _, err := DefaultClient().FetchWellKnown(context.Background(), srv.URL); !errors.Is(err, ErrRedirectRejected) {
		t.Errorf("two redirects: want ErrRedirectRejected, got %v", err)
	}

	// 307 and 308 are not among the redirects the spec lets a consumer follow.
	for _, code := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		m := http.NewServeMux()
		m.HandleFunc("/.well-known/aeo.json", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/canonical", code)
		})
		m.HandleFunc("/canonical", serveDoc)
		s := httptest.NewServer(m)
		_, err := DefaultClient().FetchWellKnown(context.Background(), s.URL)
		s.Close()
		if !errors.Is(err, ErrRedirectRejected) {
			t.Errorf("HTTP %d: want ErrRedirectRejected, got %v", code, err)
		}
	}
}

func TestFetchWellKnown_KeepsCallerCheckRedirect(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/aeo.json", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/canonical", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/canonical", serveDoc)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	sentinel := errors.New("caller policy")
	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return sentinel }}
	_, err := (&Client{HTTPClient: hc}).FetchWellKnown(context.Background(), srv.URL)
	if !errors.Is(err, sentinel) {
		t.Errorf("caller CheckRedirect not applied: %v", err)
	}
	if hc.CheckRedirect == nil || hc.Timeout != 0 {
		t.Error("caller's http.Client was modified")
	}
}

func TestFetchWellKnown_BodyLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(serveDoc))
	defer srv.Close()

	small := &Client{MaxBodyBytes: 64}
	if _, err := small.FetchWellKnown(context.Background(), srv.URL); !errors.Is(err, ErrResponseTooLarge) {
		t.Errorf("want ErrResponseTooLarge, got %v", err)
	}
	exact := &Client{MaxBodyBytes: int64(len(minimalDoc))}
	if _, err := exact.FetchWellKnown(context.Background(), srv.URL); err != nil {
		t.Errorf("body of exactly MaxBodyBytes should pass: %v", err)
	}
	huge := &Client{MaxBodyBytes: math.MaxInt64} // limit+1 would overflow
	if _, err := huge.FetchWellKnown(context.Background(), srv.URL); err != nil {
		t.Errorf("MaxBodyBytes math.MaxInt64: %v", err)
	}
	nearMax := &Client{MaxBodyBytes: math.MaxInt64 - 1}
	if _, err := nearMax.FetchWellKnown(context.Background(), srv.URL); err != nil {
		t.Errorf("MaxBodyBytes math.MaxInt64-1: %v", err)
	}
	unlimited := &Client{MaxBodyBytes: -1}
	if _, err := unlimited.FetchWellKnown(context.Background(), srv.URL); err != nil {
		t.Errorf("negative MaxBodyBytes disables the cap: %v", err)
	}
}
