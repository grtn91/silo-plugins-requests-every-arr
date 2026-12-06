package holyarrsrouter

import (
	"context"
	"net/http"
	"strings"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/holyarrs"
)

func TestApprovalModeParsing(t *testing.T) {
	for _, tc := range []struct {
		cfg  map[string]any
		silo bool
		bad  bool
	}{
		{nil, true, false},
		{map[string]any{"approval_mode": "silo"}, true, false},
		{map[string]any{"approval_mode": "HolyArrs"}, false, false},
		// approval_mode wins over the older switch.
		{map[string]any{"approval_mode": "silo", "auto_approve": false}, true, false},
		// Without approval_mode the older switch still counts.
		{map[string]any{"auto_approve": false}, false, false},
		{map[string]any{"approval_mode": "", "auto_approve": false}, false, false},
		{map[string]any{"approval_mode": "nobody"}, true, true},
	} {
		c := parse(t, tc.cfg)
		if c.AutoApprove != tc.silo || (c.FieldErrors()[keyApprovalMode] != "") != tc.bad {
			t.Errorf("%v: AutoApprove=%v errs=%v", tc.cfg, c.AutoApprove, c.FieldErrors())
		}
	}
}

func TestHolyArrsApprovalNeverApproves(t *testing.T) {
	f := newFake(t)
	f.setPerms("ask")
	tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, f.conn("c1", map[string]any{"approval_mode": "holyarrs"})))
	if tg.Status != "queued" || tg.ExternalStatus != holyarrs.StateAsked || tg.Wording.GetLabel() != "Awaiting approval" {
		t.Fatalf("target = %+v", tg)
	}
	resp, err := New().CheckStatus(context.Background(), &pluginv1.CheckStatusRequest{
		Request:     movie,
		Targets:     []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: tg.ExternalId}},
		Connections: []*pluginv1.RouterConnection{f.conn("c1", map[string]any{"approval_mode": "holyarrs"})},
	})
	if err != nil || len(resp.GetStatuses()) != 1 || resp.GetStatuses()[0].GetStatus() != "queued" {
		t.Fatalf("CheckStatus = %+v, %v", resp, err)
	}
	if _, approves, _ := f.counts(); approves != 0 {
		t.Fatalf("approves = %d, want none: HolyArrs' admins approve", approves)
	}
}

func TestHolyArrsApprovalFollowsHolyArrsDecision(t *testing.T) {
	f := newFake(t)
	f.addAsk(holyarrs.Ask{ID: 5, Kind: "movie", TMDBID: "693134", Ref: "tmdb:693134", Quality: "standard",
		State: holyarrs.StateTurnedDown})
	resp, err := New().CheckStatus(context.Background(), &pluginv1.CheckStatusRequest{
		Request:     movie,
		Targets:     []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: "5"}},
		Connections: []*pluginv1.RouterConnection{f.conn("c1", map[string]any{"approval_mode": "holyarrs"})},
	})
	if err != nil || resp.GetStatuses()[0].GetStatus() != "failed" {
		t.Fatalf("CheckStatus = %+v, %v; a turned-down ask must fail the target", resp, err)
	}
}

func TestSiloApprovalSendsLibraryFolder(t *testing.T) {
	f := newFake(t)
	tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd},
		f.conn("c1", map[string]any{"movie_library_folder": "11", "movie_pick_rules": "7", "show_library_folder": "12"})))
	if tg.Status != "queued" || len(f.approveBodies) != 1 {
		t.Fatalf("target = %+v approvals = %v", tg, f.approveBodies)
	}
	if got := f.approveBodies[0]; got.LibraryFolderID != 11 || got.PickRulesID != 7 {
		t.Fatalf("approve body = %+v, want folder 11 and rules 7", got)
	}
}

func TestSiloApprovalDefaultFolderIsLeftOut(t *testing.T) {
	f := newFake(t)
	one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, f.conn("c1", map[string]any{"movie_library_folder": "default"})))
	if len(f.approveBodies) != 1 || !f.approveBodies[0].Empty() {
		t.Fatalf("approve bodies = %+v, want one empty body", f.approveBodies)
	}
}

func TestStorageGroupConflictSaysWhoCanPick(t *testing.T) {
	f := newFake(t)
	f.onApprove = func(w http.ResponseWriter, id int64) bool {
		reply(w, 409, map[string]any{"error": "the storage group Fast leaves the pick to you", "storage_group": "Fast",
			"choices": []map[string]any{{"id": 12, "path": "/media/shows"}}})
		return true
	}
	tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, f.conn("c1", nil)))
	if tg.Status != "queued" || !strings.Contains(tg.Message, `storage group "Fast"`) || tg.ExternalId == "" {
		t.Fatalf("target = %+v, want queued with the storage group named and the ask kept", tg)
	}
}

func TestValidateRejectsChoicesWithHolyArrsApproval(t *testing.T) {
	c := parse(t, map[string]any{
		"approval_mode": "holyarrs", "movie_library_folder": "11",
		"movie_pick_rules_chosen_by": "requester", "show_library_folder_chosen_by": "admin",
	})
	errs := c.FieldErrors()
	if errs["movie_library_folder"] == "" || errs["movie_pick_rules_chosen_by"] == "" || errs["show_library_folder_chosen_by"] != "" {
		t.Fatalf("field errors = %v", errs)
	}
	if errs := parse(t, map[string]any{"movie_pick_rules_chosen_by": "requester"}).FieldErrors(); len(errs) != 0 {
		t.Fatalf("with Silo approval a requester chooser is fine, got %v", errs)
	}
	if errs := parse(t, map[string]any{"movie_pick_rules_chosen_by": "boss"}).FieldErrors(); errs["movie_pick_rules_chosen_by"] == "" {
		t.Fatalf("an unknown chooser must be an error, got %v", errs)
	}
}

func TestListConfigOptionsOffersLibraryFolders(t *testing.T) {
	f := newFake(t)
	f.setPerms("ask", "approve", "manage_library")
	resp, err := New().ListConfigOptions(context.Background(), &pluginv1.ListConfigOptionsRequest{Connection: f.conn("c1", nil)})
	if err != nil {
		t.Fatal(err)
	}
	movies := resp.GetOptionsByField()[keyMovieLibraryFolder].GetOptions()
	if len(movies) != 2 || movies[0].GetValue() != "default" || movies[1].GetValue() != "11" {
		t.Fatalf("movie folders = %v, want default and 11 (look-only 13 left out)", movies)
	}
	shows := resp.GetOptionsByField()[keyShowLibraryFolder].GetOptions()
	if len(shows) != 2 || !strings.Contains(shows[1].GetLabel(), "group Fast") {
		t.Fatalf("show folders = %v", shows)
	}
}

func TestLibraryFolderErrors(t *testing.T) {
	folders := []holyarrs.LibraryFolder{{ID: 11, Kind: "movie", Path: "/m"}, {ID: 12, Kind: "show", Path: "/s"}, {ID: 13, Kind: "movie", Path: "/o", LookOnly: true}}
	for cfg, want := range map[string]string{"99": "no Library folder", "12": "holds shows", "13": "look-only"} {
		errs := libraryFolderErrors(folders, parse(t, map[string]any{"movie_library_folder": cfg}))
		if !strings.Contains(errs[keyMovieLibraryFolder], want) {
			t.Errorf("folder %s: errs = %v, want %q", cfg, errs, want)
		}
	}
	if errs := libraryFolderErrors(folders, parse(t, map[string]any{"movie_library_folder": "11"})); len(errs) != 0 {
		t.Errorf("a fitting folder: errs = %v", errs)
	}
}

func TestTestConnectionHolyArrsApproval(t *testing.T) {
	f := newFake(t)
	f.setPerms("ask")
	r, _ := New().TestConnection(context.Background(), &pluginv1.TestConnectionRequest{Connection: f.conn("c1", map[string]any{"approval_mode": "holyarrs"})})
	if !r.GetOk() || !strings.Contains(r.GetMessage(), "wait for approval in HolyArrs") {
		t.Fatalf("TestConnection = %+v", r)
	}
	f.setPerms("ask", "auto_approve")
	r, _ = New().TestConnection(context.Background(), &pluginv1.TestConnectionRequest{Connection: f.conn("c1", map[string]any{"approval_mode": "holyarrs"})})
	if r.GetOk() || !strings.Contains(r.GetMessage(), "auto_approve permission") {
		t.Fatalf("TestConnection = %+v, want the auto_approve permission named", r)
	}
}
