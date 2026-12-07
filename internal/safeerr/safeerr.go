// Package safeerr turns errors from backend calls into messages that are safe
// to hand to Silo, whose target messages requesters and admins see, and to
// logs. A backend's own error text is never passed on: a proxy page or an
// error that echoes the request could carry a credential. HTTP errors become
// the status code with a locally written explanation; transport errors a
// fixed sentence. The plugin's own error text (which wraps those) is kept,
// with the backend part replaced.
package safeerr

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httpclient"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/safehttp"
)

// Describe returns a safe one-line message for err from a call to service
// ("Seerr", "Radarr", …).
func Describe(service string, err error) string {
	if err == nil {
		return ""
	}
	full := err.Error()
	inner, local := classify(service, err)
	if inner == "" {
		return full
	}
	// Keep the plugin's own context around the backend part.
	if i := strings.Index(full, inner); i >= 0 {
		return full[:i] + local + full[i+len(inner):]
	}
	return local
}

// classify finds the innermost backend error in err's chain and the message
// that replaces it. inner is empty when err holds no backend text.
func classify(service string, err error) (inner, local string) {
	if se, ok := errors.AsType[*httpclient.StatusError](err); ok {
		return se.Error(), Status(service, se.StatusCode)
	}
	if errors.Is(err, safehttp.ErrCrossOriginRedirect) {
		// net/http wraps it in a url.Error carrying the raw Location; only
		// the fact is passed on.
		inner := err.Error()
		if ue, ok := errors.AsType[*url.Error](err); ok {
			inner = ue.Error()
		}
		return inner, service + " redirected to another address, which the plugin does not follow with the API key; check the base URL"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return err.Error(), service + " did not answer in time"
	}
	if errors.Is(err, context.Canceled) {
		return err.Error(), "the call to " + service + " was cancelled"
	}
	if ue, ok := errors.AsType[*url.Error](err); ok {
		var ne net.Error
		if errors.As(ue, &ne) && ne.Timeout() {
			return ue.Error(), service + " did not answer in time"
		}
		return ue.Error(), "could not reach " + service + "; check the base URL and that " + service + " is running"
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "httpclient: decode response"):
		return msg, service + " sent a response that is not the expected JSON; check the base URL"
	case strings.Contains(msg, "httpclient: response too large"):
		return msg, service + " sent a response that is too large"
	case strings.Contains(msg, "httpclient: request failed"), strings.Contains(msg, "httpclient: build request"):
		return msg, "could not reach " + service + "; check the base URL and that " + service + " is running"
	}
	return "", ""
}

// Status is the message for an HTTP status from service.
func Status(service string, code int) string {
	var why string
	switch {
	case code == http.StatusUnauthorized:
		why = "rejected the API key"
	case code == http.StatusForbidden:
		why = "the API key may not do this"
	case code == http.StatusNotFound:
		why = "not found; check the base URL"
	case code == http.StatusConflict:
		why = "conflict"
	case code == http.StatusTooManyRequests:
		why = "rate limited; try again later"
	case code >= 500:
		why = service + " or a proxy in front of it failed"
	case code >= 400:
		why = "the request was rejected"
	default:
		why = "unexpected answer"
	}
	return fmt.Sprintf("%s answered HTTP %d (%s)", service, code, why)
}

// secretish matches strings that look like credentials: HolyArrs key and
// token prefixes, key=value pairs naming a key, token or password (quoted
// values whole, JSON keys included), bearer tokens, and long hex runs such as
// *arr API keys.
var secretish = regexp.MustCompile(`(?i)\b(?:hak|hap)_[A-Za-z0-9]+|` +
	`(?:api[_-]?key|apikey|token|password|secret|authorization)"?\s*[=:]\s*(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|\S+)|` +
	`bearer\s+\S+|` +
	`\b[A-Fa-f0-9]{24,}\b`)

// base64ish is a long run of base64 characters, such as a Seerr API key. A
// run counts only with upper case, lower case and a digit and no separator,
// so long file names and titles ("The-Lord-of-the-Rings…") stay.
var base64ish = regexp.MustCompile(`[A-Za-z0-9+/]{32,}={0,2}`)

func keyLike(s string) bool {
	// A run with a slash is a path unless it ends like base64 does.
	if strings.Contains(s, "/") && !strings.HasSuffix(s, "=") {
		return false
	}
	var upper, lower, digit bool
	for _, c := range s {
		switch {
		case c >= 'A' && c <= 'Z':
			upper = true
		case c >= 'a' && c <= 'z':
			lower = true
		case c >= '0' && c <= '9':
			digit = true
		}
	}
	return upper && lower && digit
}

// Scrub removes anything credential-like from backend-authored text that is
// passed on on purpose (a HolyArrs notice or problem), and every occurrence
// of the given known secrets.
func Scrub(s string, known ...string) string {
	for _, k := range known {
		if k = strings.TrimSpace(k); len(k) >= 8 {
			s = strings.ReplaceAll(s, k, "[redacted]")
		}
	}
	s = secretish.ReplaceAllString(s, "[redacted]")
	return base64ish.ReplaceAllStringFunc(s, func(m string) string {
		if keyLike(m) {
			return "[redacted]"
		}
		return m
	})
}

// tokenPattern is what a backend status name looks like ("downloading",
// "completed/importPending", "approved/searching").
var tokenPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_/-]{0,63}$`)

// Token passes on a backend status name only when it looks like one; Silo
// stores and logs external statuses, so other text becomes "unknown".
func Token(s string) string {
	if s == "" || tokenPattern.MatchString(s) {
		return s
	}
	return "unknown"
}
