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
//   - "<ask id>~a<pick rules>.<library folder>.<h|k>": Silo approves this ask
//     and the plugin's approval at Fulfill did not settle it (an error, a lost
//     answer, or an approval HolyArrs may still roll back). CheckStatus
//     approves it while it waits, with exactly this body, after checking it is
//     still the ask for this title and tier.
//
// The id is opaque to Silo, which stores it as text and matches poll answers
// by quality and connection. The marker is never sent to HolyArrs.

// pendingApproval is the approval a marked target still owes.
type pendingApproval struct {
	Body  holyarrs.ApproveBody
	FourK bool
}

// targetRef is a parsed external id.
type targetRef struct {
	AskID   int64
	Pending *pendingApproval
}

var targetRefPattern = regexp.MustCompile(`^([1-9][0-9]{0,17})(?:~a([0-9]{1,18})\.([0-9]{1,18})\.([hk]))?$`)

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
	return fmt.Sprintf("%s~a%d.%d.%s", id, pending.Body.PickRulesID, pending.Body.LibraryFolderID, tier)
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
	ref.Pending = &pendingApproval{
		Body:  holyarrs.ApproveBody{PickRulesID: rules, LibraryFolderID: folder},
		FourK: m[4] == "k",
	}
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
