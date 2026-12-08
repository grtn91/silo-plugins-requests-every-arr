package seerrrouter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

func connWith(t *testing.T, cfg map[string]any) Connection {
	t.Helper()
	s, err := structpb.NewStruct(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return connectionFromRouter(&pluginv1.RouterConnection{Id: "c1", Config: s})
}

func TestApprovalModeParsing(t *testing.T) {
	for _, tc := range []struct {
		cfg     map[string]any
		inSeerr bool
		bad     string
	}{
		{map[string]any{}, false, ""},
		{map[string]any{"requester_mode": "mapped", "approval_mode": "seerr"}, true, ""},
		{map[string]any{"requester_mode": "mapped", "approval_mode": "silo", "auto_approve": false}, false, ""},
		// The older auto_approve switch is not read: approval_mode is the only input.
		{map[string]any{"requester_mode": "mapped", "auto_approve": false}, false, ""},
		{map[string]any{"auto_approve": false}, false, ""},
		{map[string]any{"approval_mode": "seerr"}, true, keyApprovalMode},
		{map[string]any{"approval_mode": "nobody"}, false, keyApprovalMode},
	} {
		c := connWith(t, tc.cfg)
		errs := c.FieldErrors()
		if c.ApprovalInSeerr != tc.inSeerr || c.AutoApprove == tc.inSeerr || (tc.bad == "") != (len(errs) == 0) || (tc.bad != "" && errs[tc.bad] == "") {
			t.Errorf("%v: inSeerr=%v auto=%v errs=%v", tc.cfg, c.ApprovalInSeerr, c.AutoApprove, errs)
		}
	}
}

func TestApprovalInSeerrRejectsRequesterChoosers(t *testing.T) {
	errs := connWith(t, map[string]any{
		"requester_mode": "mapped", "approval_mode": "seerr",
		"radarr_profile_chosen_by": "requester", "sonarr_folder_chosen_by": "approver", "radarr_folder_chosen_by": "admin",
	}).FieldErrors()
	if errs["radarr_profile_chosen_by"] == "" || errs["sonarr_folder_chosen_by"] == "" || errs["radarr_folder_chosen_by"] != "" {
		t.Fatalf("field errors = %v", errs)
	}
	if errs := connWith(t, map[string]any{"radarr_profile_chosen_by": "requester"}).FieldErrors(); len(errs) != 0 {
		t.Fatalf("with Silo approval a requester chooser is fine, got %v", errs)
	}
}

func TestApprovalInSeerrNeverFallsBackToAdmin(t *testing.T) {
	created := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/user":
			http.Error(w, "boom", http.StatusInternalServerError)
		case r.URL.Path == "/api/v1/request":
			created++
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":55,"status":2,"media":{"status":3,"tmdbId":42}}`))
		}
	}))
	defer srv.Close()
	cfg, _ := structpb.NewStruct(map[string]any{"requester_mode": "mapped", "approval_mode": "seerr"})
	resp, err := (&Server{}).Fulfill(context.Background(), &pluginv1.FulfillRequest{
		Request:     &pluginv1.RequestDescriptor{MediaType: "movie", ExternalIds: map[string]string{"tmdb": "42"}, RequesterEmail: "bob@example.com"},
		Qualities:   []*pluginv1.RequestedQuality{{Id: "1080p"}},
		Connections: []*pluginv1.RouterConnection{{Id: "c1", BaseUrl: srv.URL, ApiKey: "k", Config: cfg}},
	})
	if err != nil || len(resp.GetTargets()) != 1 || resp.Targets[0].Status != "failed" ||
		!strings.Contains(resp.Targets[0].Message, "could not map") || created != 0 {
		t.Fatalf("resp = %+v err = %v created = %d; want a failed target and no request as admin", resp, err, created)
	}
}

// Requester ids are local to one Seerr: each connection maps the requester
// on its own Seerr, and a failure there fails only that connection.
func TestRequesterMappedPerConnection(t *testing.T) {
	type seen struct {
		users   int
		userIDs []int
	}
	newSeerr := func(userID int, fail bool, st *seen) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/api/v1/user":
				st.users++
				if fail {
					http.Error(w, "boom", http.StatusInternalServerError)
					return
				}
				_, _ = w.Write([]byte(fmt.Sprintf(`{"results":[{"id":%d,"email":"bob@example.com"}]}`, userID)))
			case r.URL.Path == "/api/v1/request" && r.Method == http.MethodPost:
				var body struct {
					UserID int `json:"userId"`
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				st.userIDs = append(st.userIDs, body.UserID)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":55,"status":1,"media":{"status":2,"tmdbId":42}}`))
			}
		}))
	}
	var a, b, c seen
	srvA, srvB, srvC := newSeerr(7, false, &a), newSeerr(9, false, &b), newSeerr(0, true, &c)
	defer srvA.Close()
	defer srvB.Close()
	defer srvC.Close()
	cfgSilo, _ := structpb.NewStruct(map[string]any{"requester_mode": "mapped"})
	cfgSeerr, _ := structpb.NewStruct(map[string]any{"requester_mode": "mapped", "approval_mode": "seerr"})
	resp, err := (&Server{}).Fulfill(context.Background(), &pluginv1.FulfillRequest{
		Request:   &pluginv1.RequestDescriptor{MediaType: "movie", ExternalIds: map[string]string{"tmdb": "42"}, RequesterEmail: "bob@example.com"},
		Qualities: []*pluginv1.RequestedQuality{{Id: "1080p"}},
		Connections: []*pluginv1.RouterConnection{
			{Id: "a", BaseUrl: srvA.URL, ApiKey: "k", Config: cfgSilo},
			{Id: "b", BaseUrl: srvB.URL, ApiKey: "k", Config: cfgSeerr},
			{Id: "c", BaseUrl: srvC.URL, ApiKey: "k", Config: cfgSeerr},
		},
	})
	if err != nil || len(resp.GetTargets()) != 3 {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
	if len(a.userIDs) != 1 || a.userIDs[0] != 7 || len(b.userIDs) != 1 || b.userIDs[0] != 9 || len(c.userIDs) != 0 {
		t.Fatalf("user ids sent: a=%v b=%v c=%v", a.userIDs, b.userIDs, c.userIDs)
	}
	for _, tg := range resp.Targets {
		if want := map[string]string{"a": "queued", "b": "queued", "c": "failed"}[tg.ConnectionId]; tg.Status != want {
			t.Fatalf("target %s = %+v, want %s", tg.ConnectionId, tg, want)
		}
	}
}

func TestPendingRequestSaysAwaitingApprovalInSeerr(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/user" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"results":[{"id":7,"email":"bob@example.com"}],"pageInfo":{"pages":1}}`))
		case r.URL.Path == "/api/v1/request" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":55,"status":1,"media":{"status":2,"tmdbId":42}}`))
		case r.URL.Path == "/api/v1/request/55":
			_, _ = w.Write([]byte(`{"id":55,"status":1,"media":{"status":2,"tmdbId":42}}`))
		default:
			http.Error(w, "unexpected "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()
	cfg, _ := structpb.NewStruct(map[string]any{"requester_mode": "mapped", "approval_mode": "seerr"})
	conn := &pluginv1.RouterConnection{Id: "c1", BaseUrl: srv.URL, ApiKey: "k", Config: cfg}
	desc := &pluginv1.RequestDescriptor{MediaType: "movie", ExternalIds: map[string]string{"tmdb": "42"}, RequesterEmail: "bob@example.com"}
	resp, err := (&Server{}).Fulfill(context.Background(), &pluginv1.FulfillRequest{
		Request: desc, Qualities: []*pluginv1.RequestedQuality{{Id: "1080p"}}, Connections: []*pluginv1.RouterConnection{conn},
	})
	if err != nil || len(resp.GetTargets()) != 1 {
		t.Fatalf("Fulfill = %+v, %v", resp, err)
	}
	if tg := resp.GetTargets()[0]; tg.GetStatus() != "queued" || tg.GetWording().GetLabel() != "Awaiting approval" {
		t.Fatalf("target = %+v", tg)
	}
	st, err := (&Server{}).CheckStatus(context.Background(), &pluginv1.CheckStatusRequest{
		Request: desc, Connections: []*pluginv1.RouterConnection{conn},
		Targets: []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: "55"}},
	})
	if err != nil || len(st.GetStatuses()) != 1 || st.GetStatuses()[0].GetWording().GetDetail() != "Waiting for approval in Seerr." {
		t.Fatalf("CheckStatus = %+v, %v", st, err)
	}
}

func TestFulfillFailsTargetsOfMisconfiguredConnection(t *testing.T) {
	cfg, _ := structpb.NewStruct(map[string]any{"approval_mode": "seerr"})
	resp, err := (&Server{}).Fulfill(context.Background(), &pluginv1.FulfillRequest{
		Request:     &pluginv1.RequestDescriptor{MediaType: "movie", ExternalIds: map[string]string{"tmdb": "42"}},
		Qualities:   []*pluginv1.RequestedQuality{{Id: "1080p"}, {Id: "2160p", Is4K: true}},
		Connections: []*pluginv1.RouterConnection{{Id: "c1", BaseUrl: "http://127.0.0.1:1", ApiKey: "k", Config: cfg}},
	})
	if err != nil || len(resp.GetTargets()) != 2 || resp.GetTargets()[0].GetStatus() != "failed" ||
		!strings.Contains(resp.GetTargets()[0].GetMessage(), "Mapped") {
		t.Fatalf("resp = %+v, %v", resp, err)
	}
}

// A Seerr error body that echoes the key never reaches the target message.
func TestSeerrErrorTextIsNotPassedOn(t *testing.T) {
	const echoed = "c2VjcmV0LWtleS10aGF0LXNlZXJyLWVjaG9lZA=="
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"database error for key ` + echoed + `"}`))
	}))
	defer srv.Close()
	resp, err := (&Server{}).Fulfill(context.Background(), &pluginv1.FulfillRequest{
		Request:     &pluginv1.RequestDescriptor{MediaType: "movie", ExternalIds: map[string]string{"tmdb": "42"}},
		Qualities:   []*pluginv1.RequestedQuality{{Id: "1080p"}},
		Connections: []*pluginv1.RouterConnection{{Id: "c1", BaseUrl: srv.URL, ApiKey: echoed}},
	})
	if err != nil || len(resp.GetTargets()) != 1 {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
	if m := resp.Targets[0].GetMessage(); strings.Contains(m, echoed) || strings.Contains(m, "database error") || !strings.Contains(m, "HTTP 500") {
		t.Fatalf("message = %q", m)
	}
}

// Seerr creates the user but answers without an id: nothing to attribute
// the request to, so approval in Seerr fails rather than sending it as admin.
func TestCreatedUserWithoutIDIsAMappingFailure(t *testing.T) {
	created := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/user" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"results":[]}`))
		case r.URL.Path == "/api/v1/user" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/api/v1/request":
			created++
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer srv.Close()
	for _, cfg := range []map[string]any{
		{"requester_mode": "mapped", "approval_mode": "seerr"},
		{"requester_mode": "mapped", "require_mapped_user": true},
	} {
		c, _ := structpb.NewStruct(cfg)
		resp, err := (&Server{}).Fulfill(context.Background(), &pluginv1.FulfillRequest{
			Request:     &pluginv1.RequestDescriptor{MediaType: "movie", ExternalIds: map[string]string{"tmdb": "42"}, RequesterEmail: "bob@example.com"},
			Qualities:   []*pluginv1.RequestedQuality{{Id: "1080p"}},
			Connections: []*pluginv1.RouterConnection{{Id: "c1", BaseUrl: srv.URL, ApiKey: "k", Config: c}},
		})
		if err != nil || len(resp.GetTargets()) != 1 || resp.Targets[0].Status != "failed" {
			t.Fatalf("%v: resp = %+v err = %v", cfg, resp, err)
		}
	}
	if created != 0 {
		t.Fatalf("requests created = %d, want none", created)
	}
}
