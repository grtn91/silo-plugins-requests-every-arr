package holyarrsrouter

import (
	"net/http"
	"strings"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/holyarrs"
)

// A Silo route sets approval to HolyArrs for this request, but the saved
// connection says Silo. Silo polls with the saved config: the poll must not
// approve what the route left to HolyArrs' admins.
func TestRouteApprovalInHolyArrsSurvivesSavedSiloConfig(t *testing.T) {
	f := newFake(t)
	f.setPerms("ask")
	routed := f.conn("c1", map[string]any{"approval_mode": "holyarrs"})
	tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, routed))
	if tg.ExternalId != "101" || tg.ExternalStatus != holyarrs.StateAsked {
		t.Fatalf("target = %+v, want a plain id", tg)
	}
	f.setPerms("ask", "approve")
	saved := f.conn("c1", map[string]any{"approval_mode": "silo"})
	for range 3 {
		checkStatusFor(t, movie, []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: tg.ExternalId}}, saved)
	}
	if _, approves, _ := f.counts(); approves != 0 {
		t.Fatalf("approves = %d, want 0", approves)
	}
}

// The requester picked a folder; the first approval failed. The retry, made
// with the saved config (no pick), must still send the requester's folder.
func TestRetryKeepsTheRequestPicks(t *testing.T) {
	f := newFake(t)
	fail := true
	f.onApprove = func(w http.ResponseWriter, id int64) bool {
		if fail {
			fail = false
			reply(w, 503, map[string]string{"error": "metadata server slow"})
			return true
		}
		return false
	}
	picked := f.conn("c1", map[string]any{"movie_library_folder": "11", "movie_pick_rules": "7"})
	tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, picked))
	if tg.ExternalId != "101~a7.11.h.standard" {
		t.Fatalf("target = %+v", tg)
	}
	sts := checkStatusFor(t, movie, []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: tg.ExternalId}}, f.conn("c1", nil))
	if len(sts) != 1 || sts[0].ExternalStatus != "approved/searching" {
		t.Fatalf("statuses = %+v", sts)
	}
	if len(f.approveBodies) != 2 || f.approveBodies[1] != (holyarrs.ApproveBody{PickRulesID: 7, LibraryFolderID: 11}) {
		t.Fatalf("approve bodies = %+v", f.approveBodies)
	}
}

// HolyArrs wrote approved, then put the ask back to asked when adding failed:
// the marker stays, and the next poll approves again.
func TestApprovedButAddingKeepsTheMarker(t *testing.T) {
	f := newFake(t)
	f.onApprove = func(w http.ResponseWriter, id int64) bool {
		a := f.find(id)
		a.State, a.Adding = holyarrs.StateApproved, true
		reply(w, 200, map[string]any{"ask": a})
		return true
	}
	tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, f.conn("c1", nil)))
	if !strings.Contains(tg.ExternalId, "~a") {
		t.Fatalf("target = %+v, want the approval still owed", tg)
	}
	f.mu.Lock()
	f.find(101).State, f.find(101).Adding = holyarrs.StateAsked, false
	f.onApprove = nil
	f.mu.Unlock()
	checkStatusFor(t, movie, []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: tg.ExternalId}}, f.conn("c1", nil))
	if _, approves, _ := f.counts(); approves != 2 {
		t.Fatalf("approves = %d, want the rolled-back ask approved again", approves)
	}
}

func TestMarkedAskForAnotherTitleIsNotApproved(t *testing.T) {
	f := newFake(t)
	// The connection now points at a HolyArrs where ask 1 is another title.
	f.addAsk(holyarrs.Ask{ID: 1, Kind: "movie", TMDBID: "11", Ref: "tmdb:11", Quality: "standard", State: holyarrs.StateAsked})
	f.addAsk(holyarrs.Ask{ID: 2, Kind: "movie", TMDBID: "693134", Ref: "tmdb:693134", Quality: "4k", FourK: true, State: holyarrs.StateAsked})
	sts := checkStatusFor(t, movie, []*pluginv1.TargetRef{
		{Quality: "1080p", ConnectionId: "c1", ExternalId: "1~a0.0.h.standard"},
		{Quality: "1080p", ConnectionId: "c1", ExternalId: "2~a0.0.h.standard"}, // an HD marker on a 4K ask
	}, f.conn("c1", nil))
	if _, approves, _ := f.counts(); approves != 0 {
		t.Fatalf("approves = %d, want 0", approves)
	}
	// Neither is reported: they are not the asks the targets were made for.
	if len(sts) != 0 {
		t.Fatalf("statuses = %+v", sts)
	}
}

func TestMalformedIDIsNeitherReadNorApproved(t *testing.T) {
	f := newFake(t)
	f.addAsk(holyarrs.Ask{ID: 1, Kind: "movie", TMDBID: "693134", Ref: "tmdb:693134", Quality: "standard", State: holyarrs.StateAsked})
	sts := checkStatusFor(t, movie, []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: "1~a7.x.h"}}, f.conn("c1", nil))
	if len(sts) != 0 {
		t.Fatalf("statuses = %+v", sts)
	}
	if _, approves, _ := f.counts(); approves != 0 {
		t.Fatal("a malformed id must not be approved")
	}
}

func TestFourKAskGetsNoFolderOrRules(t *testing.T) {
	f := newFake(t)
	cfg := map[string]any{"supports_4k": true, "fourk_quality": "4k", "movie_library_folder": "11", "movie_pick_rules": "7"}
	resp := fulfill(t, movie, []*pluginv1.RequestedQuality{uhd}, f.conn("c1", cfg))
	if len(f.approveBodies) != 1 || !f.approveBodies[0].Empty() {
		t.Fatalf("4K approve body = %+v (targets %+v), want empty", f.approveBodies, resp.Targets)
	}
}

func TestOwnLineUsedFor4KGetsNoHDFolder(t *testing.T) {
	f := newFake(t)
	f.limit = map[string]any{"qualities": map[string]any{
		"movie": []map[string]any{{"id": "standard", "name": "HD", "extra": false}, {"id": "own-uhd", "name": "UHD", "extra": true}},
		"show":  []map[string]any{{"id": "standard", "name": "HD", "extra": false}},
	}}
	cfg := map[string]any{"supports_4k": true, "fourk_quality": "own-uhd", "movie_library_folder": "11"}
	fulfill(t, movie, []*pluginv1.RequestedQuality{uhd}, f.conn("c1", cfg))
	if len(f.approveBodies) != 1 || !f.approveBodies[0].Empty() {
		t.Fatalf("approve bodies = %+v, want no HD folder on the own 4K line", f.approveBodies)
	}
}

func TestHolyArrsApprovalRefusesOwnerAndAutoApprove(t *testing.T) {
	for _, tc := range []struct {
		name  string
		role  string
		perms []string
		want  string
	}{
		{"owner", "owner", []string{"ask"}, "owner"},
		{"auto-approve granted after Test", "member", []string{"ask", "auto_approve"}, "auto_approve"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			f.me["role"] = tc.role
			f.setPerms(tc.perms...)
			resp := fulfill(t, movie, []*pluginv1.RequestedQuality{hd, uhd}, f.conn("c1", map[string]any{"approval_mode": "holyarrs", "supports_4k": true}))
			for _, tg := range resp.Targets {
				if tg.Status != "failed" || !strings.Contains(tg.Message, tc.want) {
					t.Fatalf("target = %+v", tg)
				}
			}
			if creates, _, _ := f.counts(); creates != 0 {
				t.Fatalf("creates = %d, want none", creates)
			}
			if f.getMe != 1 {
				t.Fatalf("GetMe calls = %d, want one shared by HD and 4K", f.getMe)
			}
		})
	}
}

func TestHolyArrsApprovalFailsClosedWhenAccountUnreadable(t *testing.T) {
	f := newFake(t)
	conn := f.conn("c1", map[string]any{"approval_mode": "holyarrs"})
	conn.ApiKey = "wrong"
	tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, conn))
	if tg.Status != "failed" || !strings.Contains(tg.Message, "could not be checked") {
		t.Fatalf("target = %+v", tg)
	}
}

func TestMessagesAreScrubbed(t *testing.T) {
	f := newFake(t)
	f.onApprove = func(w http.ResponseWriter, id int64) bool {
		a := f.find(id)
		approveInPlace(a)
		reply(w, 200, map[string]any{"ask": a, "notice": "kept the copy; debug key=" + testKey + " hak_ABCDEFGHIJKLMNOPQRSTUV"})
		return true
	}
	tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, f.conn("c1", nil)))
	if strings.Contains(tg.Message, testKey) || strings.Contains(tg.Message, "hak_ABC") || !strings.Contains(tg.Message, "kept the copy") {
		t.Fatalf("message = %q", tg.Message)
	}
}

// Fulfill joins an ask someone approved that HolyArrs is still adding: the
// approval is owed until settled, so a rollback to waiting is retried.
func TestJoinedAddingAskKeepsTheMarker(t *testing.T) {
	f := newFake(t)
	f.addAsk(holyarrs.Ask{ID: 5, Kind: "movie", TMDBID: "693134", Ref: "tmdb:693134", Quality: "standard",
		State: holyarrs.StateApproved, Adding: true})
	tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, f.conn("c1", nil)))
	if tg.ExternalId != "5~a0.0.h.standard" {
		t.Fatalf("target = %+v", tg)
	}
	f.mu.Lock()
	f.find(5).State, f.find(5).Adding = holyarrs.StateAsked, false // ErrNotAddedSlow rollback
	f.mu.Unlock()
	checkStatusFor(t, movie, []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: tg.ExternalId}}, f.conn("c1", nil))
	if _, approves, _ := f.counts(); approves != 1 {
		t.Fatalf("approves = %d, want the rolled-back ask approved", approves)
	}
}

// A 4K marker matches only an ask in its recorded line; a repointed
// connection whose ask has the same id but is a standard ask is not approved.
func TestFourKMarkerOnAStandardAskIsNotApproved(t *testing.T) {
	f := newFake(t)
	f.addAsk(holyarrs.Ask{ID: 1, Kind: "movie", TMDBID: "693134", Ref: "tmdb:693134", Quality: "standard", State: holyarrs.StateAsked})
	f.addAsk(holyarrs.Ask{ID: 2, Kind: "movie", TMDBID: "693134", Ref: "tmdb:693134", Quality: "own-uhd", State: holyarrs.StateAsked})
	sts := checkStatusFor(t, movie, []*pluginv1.TargetRef{
		{Quality: "2160p", ConnectionId: "c1", ExternalId: "1~a0.0.k.4k"},
		// An HD marker on the connection's own 4K line: the line differs.
		{Quality: "1080p", ConnectionId: "c1", ExternalId: "2~a0.0.h.standard"},
	}, f.conn("c1", nil))
	if _, approves, _ := f.counts(); approves != 0 || len(sts) != 0 {
		t.Fatalf("approves = %d statuses = %+v", approves, sts)
	}
}

// A 4K marker with options was not written by the plugin: not even read.
func TestFourKMarkerWithOptionsIsIgnored(t *testing.T) {
	f := newFake(t)
	f.addAsk(holyarrs.Ask{ID: 1, Kind: "movie", TMDBID: "693134", Ref: "tmdb:693134", Quality: "4k", FourK: true, State: holyarrs.StateAsked})
	sts := checkStatusFor(t, movie, []*pluginv1.TargetRef{{Quality: "2160p", ConnectionId: "c1", ExternalId: "1~a7.11.k.4k"}}, f.conn("c1", nil))
	if _, approves, _ := f.counts(); approves != 0 || len(sts) != 0 {
		t.Fatalf("approves = %d statuses = %+v", approves, sts)
	}
}

// HolyArrs joins a TVDB-only request to an ask made by TMDB. A poll could
// not tell that ask again from the request's ids, so no marker is written
// and the message says to approve it in HolyArrs.
func TestJoinedAskTheRequestCannotIdentifyGetsNoMarker(t *testing.T) {
	f := newFake(t)
	f.onApprove = func(w http.ResponseWriter, id int64) bool {
		reply(w, 503, map[string]string{"error": "slow"})
		return true
	}
	f.onCreate = func(w http.ResponseWriter, body holyarrs.AskBody) bool {
		a := &holyarrs.Ask{ID: 9, Kind: "show", TMDBID: "1399", Ref: "tmdb:1399", Quality: "standard", State: holyarrs.StateAsked}
		f.asks = append(f.asks, a)
		reply(w, 200, map[string]any{"ask": a, "joined": true})
		return true
	}
	tvdbOnly := &pluginv1.RequestDescriptor{MediaType: "series", Title: "GoT", ExternalIds: map[string]string{"tvdb": "121361"}}
	tg := one(t, fulfill(t, tvdbOnly, []*pluginv1.RequestedQuality{hd}, f.conn("c1", nil)))
	// One instruction, not a promised retry next to it.
	if tg.ExternalId != "9" || !strings.Contains(tg.Message, "approve it in HolyArrs") || strings.Contains(tg.Message, "retried") {
		t.Fatalf("target = %+v", tg)
	}
}

func TestHolyArrsApprovalRefusesAnIdentityWithoutRole(t *testing.T) {
	for name, edit := range map[string]func(m map[string]any){
		"no role":  func(m map[string]any) { delete(m, "role") },
		"no perms": func(m map[string]any) { delete(m, "perms") },
		"odd role": func(m map[string]any) { m["role"] = "superuser" },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			edit(f.me)
			tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, f.conn("c1", map[string]any{"approval_mode": "holyarrs"})))
			if tg.Status != "failed" {
				t.Fatalf("target = %+v", tg)
			}
			if creates, _, _ := f.counts(); creates != 0 {
				t.Fatalf("creates = %d", creates)
			}
		})
	}
}

func TestUnknownStateIsNotPassedOn(t *testing.T) {
	f := newFake(t)
	f.addAsk(holyarrs.Ask{ID: 1, Kind: "movie", State: "weird state: apikey=abc"})
	sts := checkStatus(t, []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: "1"}}, f.conn("c1", nil))
	if len(sts) != 1 || sts[0].ExternalStatus != "unknown" {
		t.Fatalf("statuses = %+v", sts)
	}
}

// A marked target whose ask is now a finished, different title is not
// reported: its status would describe someone else's request.
func TestMarkedTerminalAskForAnotherTitleIsNotReported(t *testing.T) {
	f := newFake(t)
	f.addAsk(holyarrs.Ask{ID: 1, Kind: "movie", TMDBID: "11", Ref: "tmdb:11", Quality: "standard", State: holyarrs.StateTurnedDown})
	sts := checkStatusFor(t, movie, []*pluginv1.TargetRef{{Quality: "1080p", ConnectionId: "c1", ExternalId: "1~a0.0.h.standard"}}, f.conn("c1", nil))
	if len(sts) != 0 {
		t.Fatalf("statuses = %+v", sts)
	}
}

// An approval answer with a line that is not a HolyArrs line id never
// reaches the external id.
func TestOddLineIsNotWrittenIntoTheID(t *testing.T) {
	for _, line := range []string{"", "Weird Line; apikey=x"} {
		f := newFake(t)
		f.onApprove = func(w http.ResponseWriter, id int64) bool {
			a := *f.find(id)
			a.Quality = line
			reply(w, 503, map[string]string{"error": "slow"})
			f.find(id).Quality = line
			return true
		}
		tg := one(t, fulfill(t, movie, []*pluginv1.RequestedQuality{hd}, f.conn("c1", nil)))
		if _, ok := parseTargetRef(tg.ExternalId); !ok || strings.Contains(tg.ExternalId, "~") {
			t.Fatalf("line %q: target = %+v", line, tg)
		}
	}
}
