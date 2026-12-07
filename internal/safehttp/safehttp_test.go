package safehttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSameOriginRedirectIsFollowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusFound)
			return
		}
		if r.Header.Get("X-Api-Key") != "k" {
			t.Errorf("key not sent on the same-origin hop")
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	var out struct{ OK bool }
	if err := New(srv.URL, "k").GetJSON(context.Background(), "/old", &out); err != nil || !out.OK {
		t.Fatalf("GetJSON = %v, %+v", err, out)
	}
}

func TestCrossOriginRedirectKeepsTheKey(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = leaked || r.Header.Get("X-Api-Key") != ""
		_, _ = w.Write([]byte(`{}`))
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
	}))
	defer srv.Close()
	err := New(srv.URL, "secret").GetJSON(context.Background(), "/api", nil)
	if !errors.Is(err, ErrCrossOriginRedirect) || leaked {
		t.Fatalf("err = %v leaked = %v; want a refused redirect and no key sent", err, leaked)
	}
}

func TestOriginNormalizes(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{"http://Example.com/x", "http://example.com:80/y", true},
		{"https://h/x", "https://h:443/y", true},
		{"https://h/x", "http://h/x", false},
		{"http://h:8080/", "http://h:8081/", false},
		{"http://h/", "http://evil/", false},
	} {
		a, _ := http.NewRequest("GET", tc.a, nil)
		b, _ := http.NewRequest("GET", tc.b, nil)
		if (origin(a.URL) == origin(b.URL)) != tc.same {
			t.Errorf("%s vs %s: same=%v", tc.a, tc.b, !tc.same)
		}
	}
}

func TestRedirectLimit(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/again", http.StatusFound)
	}))
	defer srv.Close()
	if err := New(srv.URL, "k").GetJSON(context.Background(), "/", nil); err == nil {
		t.Fatal("an endless redirect must fail")
	}
}
