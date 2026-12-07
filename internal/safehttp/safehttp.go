// Package safehttp builds the HTTP client every backend call goes through.
// The SDK's default client follows any redirect and, because X-Api-Key is not
// one of the headers Go drops on a cross-origin redirect, would send the
// backend's API key to wherever a server or proxy redirects it, including
// from https to plain http. This client follows a redirect only to the same
// origin (scheme, host and port), keeps TLS verification and the SDK's
// timeout, and bounds the hops.
package safehttp

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httpclient"
)

// Timeout matches the SDK's default client.
const Timeout = 2 * time.Minute

// maxRedirects bounds same-origin redirects; setting CheckRedirect replaces
// Go's own limit of 10.
const maxRedirects = 5

// ErrCrossOriginRedirect is the error a refused redirect wraps.
var ErrCrossOriginRedirect = errors.New("redirect to another origin refused")

// Client is the shared client, so its connection pool survives across calls.
var Client = &http.Client{Timeout: Timeout, CheckRedirect: checkRedirect}

// New returns an SDK JSON client for one backend that uses Client.
func New(baseURL, apiKey string) *httpclient.Client {
	return httpclient.New(baseURL, apiKey, Client)
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if origin(req.URL) != origin(via[0].URL) {
		// Name only the scheme and host: the target URL could carry a token.
		return fmt.Errorf("%w (%s to %s)", ErrCrossOriginRedirect, schemeHost(via[0].URL), schemeHost(req.URL))
	}
	return nil
}

// origin is scheme://host:port with the scheme and host lower-cased and the
// default port made explicit, so http://Example and http://example:80 match.
func origin(u *url.URL) string {
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		switch scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	return scheme + "://" + net.JoinHostPort(host, port)
}

func schemeHost(u *url.URL) string { return strings.ToLower(u.Scheme) + "://" + u.Host }
