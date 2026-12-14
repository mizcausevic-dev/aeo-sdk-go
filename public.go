package aeo

import (
	"errors"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"syscall"
)

// PublicClient is an opt-in HTTPS client for untrusted public origins.
// Keep the supplied transport intact. It deliberately ignores proxy settings.
func PublicClient() *Client {
	dialer := &net.Dialer{Timeout: DefaultTimeout, Control: checkDestination}
	transport := &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: DefaultTimeout,
		IdleConnTimeout: DefaultTimeout, MaxIdleConns: 16, MaxResponseHeaderBytes: 64 << 10}
	return &Client{HTTPClient: &http.Client{Timeout: DefaultTimeout, Transport: publicTransport{transport}}}
}

type publicTransport struct{ base http.RoundTripper }

func (p publicTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil {
		return nil, errors.New("aeo: public discovery requires HTTPS")
	}
	res, err := p.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		kind, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
		if err != nil || len(res.Header.Values("Content-Type")) != 1 || (kind != "application/json" && kind != "application/aeo+json") {
			res.Body.Close()
			return nil, errors.New("aeo: expected JSON content type")
		}
	}
	return res, nil
}

// Conservative exclusions from IANA's IPv4 and IPv6 special-purpose registries.
// Restrict IPv6 to currently allocated global unicast space as well.
var excludedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

// net.Dialer calls Control for each resolved numeric socket address immediately
// before connecting, avoiding a separate lookup between check and use.
func checkDestination(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return errors.New("aeo: numeric destination required")
	}
	ip := ap.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ap.Addr().Zone() != "" ||
		(ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip)) {
		return errors.New("aeo: public IP required")
	}
	for _, prefix := range excludedNetworks {
		if prefix.Contains(ip) {
			return errors.New("aeo: special-use IP denied")
		}
	}
	return nil
}
