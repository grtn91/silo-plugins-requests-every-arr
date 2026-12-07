package safeerr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httpclient"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/safehttp"
)

func TestDescribeNeverPassesBackendText(t *testing.T) {
	se := &httpclient.StatusError{StatusCode: 400, Body: `{"message":"bad key apikey=0123456789abcdef0123456789abcdef"}`,
		Message: "bad key apikey=0123456789abcdef0123456789abcdef"}
	got := Describe("Radarr", fmt.Errorf("sonarr: read series 7: %w", se))
	if strings.Contains(got, "0123456789") || strings.Contains(got, "bad key") {
		t.Fatalf("Describe leaked backend text: %q", got)
	}
	if got != "sonarr: read series 7: Radarr answered HTTP 400 (the request was rejected)" {
		t.Fatalf("Describe = %q", got)
	}
}

func TestDescribeKeepsOwnErrors(t *testing.T) {
	if got := Describe("Sonarr", errors.New("sonarr: tvdb_id is required")); got != "sonarr: tvdb_id is required" {
		t.Fatalf("Describe = %q", got)
	}
	err := fmt.Errorf("%w (https://a to https://b)", safehttp.ErrCrossOriginRedirect)
	if got := Describe("Seerr", err); strings.Contains(got, "https://b") || !strings.Contains(got, "redirected to another address") {
		t.Fatalf("Describe = %q", got)
	}
}

func TestDescribeTransport(t *testing.T) {
	if got := Describe("Seerr", fmt.Errorf("httpclient: request failed: dial tcp 10.0.0.1:5055: connection refused")); !strings.HasPrefix(got, "could not reach Seerr") {
		t.Fatalf("Describe = %q", got)
	}
	if got := Describe("Seerr", fmt.Errorf("x: %w", context.DeadlineExceeded)); !strings.Contains(got, "did not answer in time") {
		t.Fatalf("Describe = %q", got)
	}
}

func TestScrub(t *testing.T) {
	in := "failed with key hak_abcdefABCDEF123456 token=xyz Bearer abc.def 0123456789abcdef0123456789abcdef and my-own-key-123"
	got := Scrub(in, "my-own-key-123")
	for _, leak := range []string{"hak_abc", "xyz", "abc.def", "0123456789abcdef", "my-own-key-123"} {
		if strings.Contains(got, leak) {
			t.Errorf("Scrub left %q in %q", leak, got)
		}
	}
	if keep := Scrub("No files found are eligible for import in /movies/Dune (2021)"); keep != "No files found are eligible for import in /movies/Dune (2021)" {
		t.Errorf("Scrub changed ordinary text: %q", keep)
	}
}

// A real refused redirect: net/http puts the raw Location in the error.
func TestDescribeRefusedRedirectHidesLocation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://elsewhere.invalid/cb?token=s3cr3t", http.StatusFound)
	}))
	defer srv.Close()
	var out map[string]any
	err := safehttp.New(srv.URL, "k").GetJSON(context.Background(), "/x", &out)
	got := Describe("Seerr", fmt.Errorf("seerr: list servers: %w", err))
	if err == nil || strings.Contains(got, "s3cr3t") || strings.Contains(got, "elsewhere") || !strings.Contains(got, "redirected") {
		t.Fatalf("err = %v, Describe = %q", err, got)
	}
}

func TestScrubKeepsTitlesAndRedactsKeys(t *testing.T) {
	for _, keep := range []string{
		"Imported The-Lord-of-the-Rings-The-Fellowship-of-the-Ring-2001-Extended-1080p.mkv",
		"No files in /data/Movies2021/TheFellowshipOfTheRing2001Extended",
	} {
		if got := Scrub(keep); got != keep {
			t.Errorf("Scrub(%q) = %q", keep, got)
		}
	}
	for _, in := range []string{
		`password: "two words"`,
		`{"password":"has \"quoted\" words"}`,
		`{"apiKey":"MTY5ODc2NTQzMjEwOTg3NjU0MzIxMGFiY2RlZg=="}`,
		"key MTY5ODc2NTQzMjEwOTg3NjU0MzIxMGFiY2RlZg== seen",
	} {
		got := Scrub(in)
		if strings.Contains(got, "words") || strings.Contains(got, "MTY5ODc2") {
			t.Errorf("Scrub(%q) = %q", in, got)
		}
	}
}

func TestToken(t *testing.T) {
	for in, want := range map[string]string{"": "", "completed/importPending": "completed/importPending",
		"warning": "warning", "bad status: apikey=1": "unknown", "x y": "unknown"} {
		if got := Token(in); got != want {
			t.Errorf("Token(%q) = %q, want %q", in, got, want)
		}
	}
}
