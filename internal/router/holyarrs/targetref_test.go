package holyarrsrouter

import (
	"testing"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/holyarrs"
)

func TestTargetRefRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		id      int64
		pending *pendingApproval
		want    string
	}{
		{7, nil, "7"},
		{7, &pendingApproval{}, "7~a0.0.h"},
		{123, &pendingApproval{Body: holyarrs.ApproveBody{PickRulesID: 5, LibraryFolderID: 11}, FourK: true}, "123~a5.11.k"},
	} {
		s := formatTargetRef(tc.id, tc.pending)
		if s != tc.want {
			t.Fatalf("format = %q, want %q", s, tc.want)
		}
		ref, ok := parseTargetRef(s)
		if !ok || ref.AskID != tc.id || (ref.Pending == nil) != (tc.pending == nil) ||
			(ref.Pending != nil && *ref.Pending != *tc.pending) {
			t.Fatalf("parse(%q) = %+v, %v", s, ref, ok)
		}
	}
}

func TestTargetRefRejectsMalformed(t *testing.T) {
	for _, s := range []string{"", "0", "-3", "abc", "7~", "7~a", "7~a1.2", "7~a1.2.x", "7~a-1.2.h", "7~a1.2.h~a3.4.k",
		" 7", "7 ", "7~a1.2.h ", "07", "99999999999999999999", "7~b1.2.h"} {
		if ref, ok := parseTargetRef(s); ok {
			t.Errorf("parse(%q) = %+v, want rejected", s, ref)
		}
	}
}

func TestSettled(t *testing.T) {
	for _, tc := range []struct {
		a    holyarrs.Ask
		want bool
	}{
		{holyarrs.Ask{State: holyarrs.StateAsked}, false},
		{holyarrs.Ask{State: holyarrs.StateApproved, Adding: true}, false},
		{holyarrs.Ask{State: holyarrs.StateApproved}, true},
		{holyarrs.Ask{State: holyarrs.StateTurnedDown}, true},
		{holyarrs.Ask{State: holyarrs.StateAvailable}, true},
	} {
		if got := settled(&tc.a); got != tc.want {
			t.Errorf("settled(%+v) = %v", tc.a, got)
		}
	}
}
