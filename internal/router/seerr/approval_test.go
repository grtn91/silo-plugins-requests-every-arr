package seerrrouter

import (
	"context"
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
		{map[string]any{"requester_mode": "mapped", "auto_approve": false}, true, ""},
		// Without mapped requesters auto_approve never meant Seerr approval.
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
	if err != nil || len(resp.GetTargets()) != 0 || !strings.Contains(resp.GetMessage(), "could not map") || created != 0 {
		t.Fatalf("resp = %+v err = %v created = %d; want a request-level failure and no request as admin", resp, err, created)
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
