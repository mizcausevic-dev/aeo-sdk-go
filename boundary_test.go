package aeo

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStrictJSONBoundaries(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte("{\"aeo_version\":\"0.1\",\"aeo_\\u0076ersion\":\"0.2\"}"),
		[]byte("{\"claims\":[{\"value\":{\"x\":1,\"x\":2}}]}"),
		[]byte("{\"aeo_version\":\"\xff\"}"),
		append([]byte("{}"), bytes.Repeat([]byte(" "), int(DefaultMaxBodyBytes))...),
	} {
		if _, err := ParseDocument(raw); err == nil {
			t.Errorf("accepted ambiguous or oversized input (%d bytes)", len(raw))
		}
	}
	if _, err := ParseDocument(loadFixture(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseDocument(bytes.Repeat([]byte(" "), int(DefaultMaxBodyBytes)+1)); !errors.Is(err, ErrResponseTooLarge) {
		t.Error("missing size error")
	}
}

func TestPublicDestinations(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:443", "10.0.0.1:443", "[::ffff:127.0.0.1]:443", "[::1]:443",
		"169.254.169.254:443", "192.88.99.1:443", "100.64.0.1:443", "[2001:db8::1]:443", "[fd00::1]:443", "bad"} {
		if checkDestination("tcp", addr, nil) == nil {
			t.Error(addr)
		}
	}
	for _, addr := range []string{"1.1.1.1:443", "[2606:4700:4700::1111]:443"} {
		if err := checkDestination("tcp", addr, nil); err != nil {
			t.Error(err)
		}
	}
	if _, err := PublicClient().FetchWellKnown(context.Background(), "http://example.invalid"); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Error(err)
	}
	if _, err := PublicClient().FetchWellKnown(context.Background(), "https://127.0.0.1"); err == nil || !strings.Contains(err.Error(), "public IP") {
		t.Error(err)
	}
}

type mediaStub string

func (m mediaStub) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{string(m)}}, Body: io.NopCloser(strings.NewReader(minimalDoc))}, nil
}

func TestPublicContentTypes(t *testing.T) {
	for _, tc := range []struct {
		mime string
		ok   bool
	}{{"application/json; charset=utf-8", true}, {"application/aeo+json", true}, {"text/html", false}, {"", false}} {
		client := PublicClient()
		client.HTTPClient.Transport = publicTransport{mediaStub(tc.mime)}
		_, err := client.FetchWellKnown(context.Background(), "https://example.com")
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.mime, err)
		}
	}
}

func TestHTTPSLinkPolicy(t *testing.T) {
	doc, err := ParseDocument([]byte(minimalDoc))
	if err != nil {
		t.Fatal(err)
	}
	if err = doc.ValidateHTTPS(); err != nil {
		t.Fatal(err)
	}
	doc.Entity.CanonicalURL = "javascript:void(0)"
	if doc.ValidateHTTPS() == nil {
		t.Error("expected web scheme rejection")
	}
}
