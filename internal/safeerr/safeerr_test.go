package safeerr

import (
	"context"
	"errors"
	"fmt"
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
	if got := Describe("Seerr", err); !strings.Contains(got, "redirect to another origin refused") {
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
