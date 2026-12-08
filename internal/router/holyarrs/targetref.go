package holyarrsrouter

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/holyarrs"
)

// A target's external id records what Fulfill decided, because Silo polls
// CheckStatus with the connection's saved config: without a route's
// overrides and without the requester's or approver's picks. CheckStatus must
// therefore never decide approval from the config it is handed.
//
//   - "<ask id>": nothing is left for the plugin to do. The ask was approved,
//     or approval is HolyArrs' (approval_mode holyarrs), or the plugin did not
//     try to approve it. CheckStatus only reads it.
//   - "<ask id>~a<pick rules>.<library folder>.<h|k>.<line>": Silo approves this ask
//     and the plugin's approval at Fulfill did not settle it (an error, a lost
//     answer, or an approval HolyArrs may still roll back). CheckStatus
//     approves it while it waits, with exactly this body, after checking it is
//     still the ask for this title, tier (h: HD, k: 4K) and quality line.
//     A 4K marker never carries options: HolyArrs uses its 4K settings.
//
// The id is opaque to Silo, which stores it as text and matches poll answers
// by quality and connection. The marker is never sent to HolyArrs.

// pendingApproval is the approval a marked target still owes.
type pendingApproval struct {
	Body  holyarrs.ApproveBody
	FourK bool
	Line  string // the ask's quality line (standard, 4k or own-…)
}

// targetRef is a parsed external id.
type targetRef struct {
	AskID   int64
	Pending *pendingApproval
}

var targetRefPattern = regexp.MustCompile(`^([1-9][0-9]{0,18})(?:~a(0|[1-9][0-9]{0,18})\.(0|[1-9][0-9]{0,18})\.([hk])\.(standard|4k|own-[a-z0-9]{1,20}))?$`)

// formatTargetRef builds a target's external id.
func formatTargetRef(askID int64, pending *pendingApproval) string {
	id := strconv.FormatInt(askID, 10)
	if pending == nil {
		return id
	}
	tier := "h"
	if pending.FourK {
		tier = "k"
	}
	return fmt.Sprintf("%s~a%d.%d.%s.%s", id, pending.Body.PickRulesID, pending.Body.LibraryFolderID, tier, pending.Line)
}

// parseTargetRef reads an external id. ok is false for anything that is not
// exactly one of the two forms: such a target is neither read nor approved.
func parseTargetRef(s string) (ref targetRef, ok bool) {
	m := targetRefPattern.FindStringSubmatch(s)
	if m == nil {
		return targetRef{}, false
	}
	id, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || id <= 0 {
		return targetRef{}, false
	}
	ref.AskID = id
	if m[2] == "" {
		return ref, true
	}
	rules, err1 := strconv.ParseInt(m[2], 10, 64)
	folder, err2 := strconv.ParseInt(m[3], 10, 64)
	if err1 != nil || err2 != nil || rules < 0 || folder < 0 {
		return targetRef{}, false
	}
	p := &pendingApproval{
		Body:  holyarrs.ApproveBody{PickRulesID: rules, LibraryFolderID: folder},
		FourK: m[4] == "k",
		Line:  m[5],
	}
	// Fulfill never records options for 4K; a 4K marker that has them was
	// not written by this plugin.
	if p.FourK && !p.Body.Empty() {
		return targetRef{}, false
	}
	ref.Pending = p
	return ref, true
}

// settled reports whether an ask needs no further approval from the plugin.
// An approved ask HolyArrs is still adding is not settled: HolyArrs writes
// approved first and puts the ask back to asked when adding fails.
func settled(a *holyarrs.Ask) bool {
	if a.State == holyarrs.StateAsked {
		return false
	}
	return !(a.State == holyarrs.StateApproved && a.Adding)
}
