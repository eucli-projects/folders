package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Public pages may use a CDN. Local sites must be explicitly selected by address;
// never follow a public page's links or redirects into a private network.
func webIconHTTPClient(raw string) *http.Client {
	origin, _ := url.Parse(raw)
	dialer := net.Dialer{Timeout: 5 * time.Second}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		explicit := origin != nil && strings.EqualFold(origin.Hostname(), host) && port == webPort(origin) && (net.ParseIP(host) != nil || strings.EqualFold(host, "localhost"))
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		var last error
		for _, candidate := range ips {
			ip := candidate.IP
			public := ip.IsGlobalUnicast() && !ip.IsPrivate()
			local := explicit && (ip.IsLoopback() || ip.IsPrivate())
			if !public && !local {
				continue
			}
			conn, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if e == nil {
				return conn, nil
			}
			last = e
		}
		if last != nil {
			return nil, last
		}
		return nil, errors.New("网页资源地址不可用")
	}
	return &http.Client{Timeout: webIconRequestTimeout, Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("网页重定向次数过多")
		}
		if req.URL.User != nil || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
			return errors.New("不允许的网页重定向")
		}
		return nil
	}}
}
func webPort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}
