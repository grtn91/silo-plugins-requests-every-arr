package arrrouter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestFixedKindRouterRefusesOtherService(t *testing.T) {
	srv := arrServer(t, "Sonarr", http.StatusOK)
	conn := connTo(t, srv.URL, "")

	if _, err := NewRadarr().ListConfigOptions(context.Background(), &pluginv1.ListConfigOptionsRequest{Connection: conn}); err == nil ||
		!strings.Contains(err.Error(), "Sonarr") {
		t.Fatalf("ListConfigOptions on a Sonarr via the Radarr router: err = %v, want a Sonarr hint", err)
	}
	resp, err := NewRadarr().TestConnection(context.Background(), &pluginv1.TestConnectionRequest{Connection: conn})
	if err != nil || resp.GetOk() {
		t.Fatalf("TestConnection = %+v, %v; want not ok", resp, err)
	}
	v, err := NewRadarr().Validate(context.Background(), &pluginv1.ValidateRequest{Connection: conn})
	if err != nil || v.GetFieldErrors()["service_kind"] == "" {
		t.Fatalf("Validate = %+v, %v; want a service_kind error", v, err)
	}
	ok, err := NewSonarr().ListConfigOptions(context.Background(), &pluginv1.ListConfigOptionsRequest{Connection: conn})
	if err != nil || ok.GetOptionsByField()["service_kind"].GetOptions()[0].GetValue() != "sonarr" {
		t.Fatalf("Sonarr router: %+v, %v", ok, err)
	}
}

func TestFixedKindRouterIgnoresSavedKind(t *testing.T) {
	// A Radarr connection whose saved service_kind is wrong or missing still
	// routes movies: the capability decides the service.
	in := NewRadarr().instance(connTo(t, "http://x", "sonarr"))
	if in.Kind != "radarr" {
		t.Fatalf("kind = %q, want radarr", in.Kind)
	}
}

func TestValidateRejectsUnknownChooser(t *testing.T) {
	resp, _ := NewRadarr().Validate(context.Background(), &pluginv1.ValidateRequest{
		Connection: sibConn("c1", map[string]any{"quality_profile_chosen_by": "boss", "root_folder_chosen_by": "requester"}),
	})
	if resp.GetFieldErrors()["quality_profile_chosen_by"] == "" || resp.GetFieldErrors()["root_folder_chosen_by"] != "" {
		t.Fatalf("field errors = %v", resp.GetFieldErrors())
	}
}

// pickServer is a Radarr with profiles 1 and 2 and the folders /movies and
// /4k. It records the add body.
func pickServer(t *testing.T) (*httptest.Server, func() map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var added map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/qualityprofile":
			_, _ = w.Write([]byte(`[{"id":1,"name":"HD"},{"id":2,"name":"UHD"}]`))
		case "/api/v3/rootfolder":
			_, _ = w.Write([]byte(`[{"path":"/movies","accessible":true},{"path":"/4k","accessible":true}]`))
		case "/api/v3/movie/lookup/tmdb":
			_, _ = w.Write([]byte(`{"title":"X","tmdbId":42,"titleSlug":"x"}`))
		case "/api/v3/movie":
			if r.Method != http.MethodPost {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			mu.Lock()
			_ = json.NewDecoder(r.Body).Decode(&added)
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":7,"tmdbId":42}`))
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() map[string]any { mu.Lock(); defer mu.Unlock(); return added }
}

func fulfillMovie(t *testing.T, srv *httptest.Server, cfg map[string]any, anime bool) *pluginv1.FulfillmentTarget {
	t.Helper()
	base := map[string]any{"is_default": true, "root_folder": "/movies", "quality_profile_id": "1"}
	for k, v := range cfg {
		base[k] = v
	}
	s, err := structpb.NewStruct(base)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := NewRadarr().Fulfill(context.Background(), &pluginv1.FulfillRequest{
		CapabilityId: "radarr",
		Request:      &pluginv1.RequestDescriptor{MediaType: "movie", ExternalIds: map[string]string{"tmdb": "42"}, Title: "X", IsAnime: anime},
		Qualities:    []*pluginv1.RequestedQuality{{Id: "1080p"}},
		Connections:  []*pluginv1.RouterConnection{{Id: "c1", BaseUrl: srv.URL, ApiKey: "k", Config: s}},
	})
	if err != nil || len(resp.GetTargets()) != 1 {
		t.Fatalf("Fulfill = %+v, %v", resp, err)
	}
	return resp.GetTargets()[0]
}

func TestFulfillSendsRequesterPicks(t *testing.T) {
	srv, added := pickServer(t)
	// Silo writes the requester's picks over the saved values; the string
	// profile id is what a dynamic select stores.
	tgt := fulfillMovie(t, srv, map[string]any{
		"quality_profile_chosen_by": "requester", "quality_profile_id": "2",
		"root_folder_chosen_by": "approver", "root_folder": "/4k",
	}, false)
	if tgt.GetStatus() != "queued" {
		t.Fatalf("target = %+v", tgt)
	}
	body := added()
	if body["qualityProfileId"] != float64(2) || body["rootFolderPath"] != "/4k" {
		t.Fatalf("add body = %v, want profile 2 in /4k", body)
	}
}

func TestFulfillFailsTargetOnStalePick(t *testing.T) {
	srv, added := pickServer(t)
	tgt := fulfillMovie(t, srv, map[string]any{"root_folder_chosen_by": "requester", "root_folder": "/gone"}, false)
	if tgt.GetStatus() != "failed" || !strings.Contains(tgt.GetMessage(), "/gone") {
		t.Fatalf("target = %+v, want failed naming /gone", tgt)
	}
	if added() != nil {
		t.Fatal("a stale pick must not add the movie")
	}
	tgt = fulfillMovie(t, srv, map[string]any{"quality_profile_chosen_by": "approver", "quality_profile_id": "9"}, false)
	if tgt.GetStatus() != "failed" || !strings.Contains(tgt.GetMessage(), "quality profile") {
		t.Fatalf("target = %+v, want failed for the profile", tgt)
	}
}

func TestFulfillAdminSavedValuesAreNotRechecked(t *testing.T) {
	srv, added := pickServer(t)
	// Chooser admin: the saved folder is sent as is, even if the server does
	// not list it (arr itself is the judge, as before).
	tgt := fulfillMovie(t, srv, map[string]any{"root_folder": "/elsewhere"}, false)
	if tgt.GetStatus() != "queued" || added()["rootFolderPath"] != "/elsewhere" {
		t.Fatalf("target = %+v body = %v", tgt, added())
	}
}

func TestFulfillAnimeOverrideWinsOverPick(t *testing.T) {
	srv, added := pickServer(t)
	tgt := fulfillMovie(t, srv, map[string]any{
		"root_folder_chosen_by": "requester", "root_folder": "/gone",
		"anime_enabled": true, "anime_root_folder": "/anime",
	}, true)
	if tgt.GetStatus() != "queued" || added()["rootFolderPath"] != "/anime" {
		t.Fatalf("target = %+v body = %v, want the anime folder", tgt, added())
	}
}

func TestValidateSiblingsOfTheOtherKindNeverConflict(t *testing.T) {
	conn := &pluginv1.RouterConnection{Id: "r1", Config: mustStruct(t, map[string]any{"service_kind": "radarr", "is_default": true})}
	sonarrSib := &pluginv1.RouterConnection{Id: "s1", Config: mustStruct(t, map[string]any{"service_kind": "sonarr", "is_default": true})}
	noKindSib := &pluginv1.RouterConnection{Id: "x1", Config: mustStruct(t, map[string]any{"is_default": true})}
	resp, err := NewRadarr().Validate(context.Background(), &pluginv1.ValidateRequest{Connection: conn, Siblings: []*pluginv1.RouterConnection{sonarrSib, noKindSib}})
	if err != nil || resp.FieldErrors["is_default"] != "" {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
	radarrSib := &pluginv1.RouterConnection{Id: "r2", Config: mustStruct(t, map[string]any{"service_kind": "radarr", "is_default": true})}
	resp, _ = NewRadarr().Validate(context.Background(), &pluginv1.ValidateRequest{Connection: conn, Siblings: []*pluginv1.RouterConnection{radarrSib}})
	if resp.FieldErrors["is_default"] == "" {
		t.Fatalf("a second Radarr HD default must conflict: %+v", resp)
	}
}

func TestValidateRejectsAConflictingSavedKind(t *testing.T) {
	conn := &pluginv1.RouterConnection{Id: "r1", Config: mustStruct(t, map[string]any{"service_kind": "sonarr"})}
	resp, err := NewRadarr().Validate(context.Background(), &pluginv1.ValidateRequest{Connection: conn})
	if err != nil || resp.FieldErrors["service_kind"] == "" {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
}

func mustStruct(t *testing.T, m map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(m)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A backend error body that echoes the key never reaches the target message.
func TestFulfillErrorTextIsNotPassedOn(t *testing.T) {
	const echoed = "0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"invalid request, apikey=` + echoed + `"}`))
	}))
	t.Cleanup(srv.Close)
	tgt := fulfillMovie(t, srv, map[string]any{"quality_profile_id": "1", "root_folder": "/movies"}, false)
	if tgt.GetStatus() != "failed" || strings.Contains(tgt.GetMessage(), echoed) || strings.Contains(tgt.GetMessage(), "invalid request") ||
		!strings.Contains(tgt.GetMessage(), "HTTP 400") {
		t.Fatalf("target = %+v", tgt)
	}
}
