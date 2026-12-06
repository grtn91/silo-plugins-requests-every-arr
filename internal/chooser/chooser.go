// Package chooser reads the "chosen by" selects that decide, per connection,
// who picks a setting the plugin declares as a requester option: the admin
// (the saved value), the requester when requesting, or the admin when
// approving. The values match the SDK's RequesterOptionChooser* constants.
package chooser

import (
	"fmt"
	"strings"
)

// The chooser values. Silo treats anything else, and a missing value, as Admin.
const (
	Admin     = "admin"
	Requester = "requester"
	Approver  = "approver"
)

// Of returns the chooser saved under field, normalized. Unknown and missing
// values read as Admin, as Silo itself reads them.
func Of(cfg map[string]any, field string) string {
	v, _ := cfg[field].(string)
	switch v = strings.TrimSpace(strings.ToLower(v)); v {
	case Requester, Approver:
		return v
	}
	return Admin
}

// LeftToOthers reports whether someone other than the saving admin may pick
// the setting the chooser governs, so its value can differ from the saved one.
func LeftToOthers(cfg map[string]any, field string) bool { return Of(cfg, field) != Admin }

// FieldErrors checks the chooser selects in fields: each must be empty or one
// of the three values.
func FieldErrors(cfg map[string]any, fields ...string) map[string]string {
	errs := map[string]string{}
	for _, field := range fields {
		raw, present := cfg[field]
		if !present || raw == nil {
			continue
		}
		v, ok := raw.(string)
		if !ok {
			errs[field] = "must be admin, requester or approver"
			continue
		}
		switch strings.TrimSpace(strings.ToLower(v)) {
		case "", Admin, Requester, Approver:
		default:
			errs[field] = fmt.Sprintf("unknown choice %q: must be admin, requester or approver", v)
		}
	}
	return errs
}

// RequireAdmin returns a field error for every chooser in fields that leaves
// its setting to someone else. Used where the backend, not Silo, approves, so
// no pick made in Silo could reach it.
func RequireAdmin(cfg map[string]any, reason string, fields ...string) map[string]string {
	errs := map[string]string{}
	for _, field := range fields {
		if LeftToOthers(cfg, field) {
			errs[field] = reason
		}
	}
	return errs
}
