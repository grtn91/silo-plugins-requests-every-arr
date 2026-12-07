package holyarrsrouter

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"net/url"
	"strconv"
	"strings"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/chooser"
	"github.com/grtn91/silo-plugins-requests-every-arr/internal/holyarrs"
)

// Config keys (manifest config_schema / admin_form).
const (
	keySupports4K = "supports_4k"
	// keyApprovalMode says who approves: Silo (the plugin approves the
	// HolyArrs ask once Silo approved the request) or HolyArrs' own admins.
	keyApprovalMode = "approval_mode"
	keyHDQuality    = "hd_quality"
	keyFourKQuality = "fourk_quality"
	// Pick rules for HD (main-copy) asks, per ask kind. HolyArrs ignores a
	// Pick rules choice for 4K asks, so there is no 4K field.
	keyMoviePickRules = "movie_pick_rules"
	keyShowPickRules  = "show_pick_rules"
	// Library folders new titles of each kind are approved into.
	keyMovieLibraryFolder = "movie_library_folder"
	keyShowLibraryFolder  = "show_library_folder"
)

// The approval modes.
const (
	approvalSilo     = "silo"
	approvalHolyArrs = "holyarrs"
)

// The "chosen by" selects of the four settings a requester or an approving
// admin may pick for one request (Silo requester options).
var chooserFields = []string{
	"movie_pick_rules_chosen_by", "movie_library_folder_chosen_by",
	"show_pick_rules_chosen_by", "show_library_folder_chosen_by",
}

// pickRulesDefault is the select value for "HolyArrs default": approve with
// no pick_rules_id, so HolyArrs applies its request settings. It is not empty
// because Silo's route editor cannot show a select option whose value is
// empty.
const pickRulesDefault = "default"

// pickRulesFields maps each Pick rules key to the ask kind it serves.
var pickRulesFields = []struct{ key, kind string }{
	{keyMoviePickRules, holyarrs.KindMovie},
	{keyShowPickRules, holyarrs.KindShow},
}

// libraryFolderFields maps each Library folder key to the ask kind it serves.
var libraryFolderFields = []struct{ key, kind string }{
	{keyMovieLibraryFolder, holyarrs.KindMovie},
	{keyShowLibraryFolder, holyarrs.KindShow},
}

// Connection is the per-call HolyArrs connection: base URL and API key (host
// chrome) plus the plugin_config fields. A Silo request route can override
// any plugin_config field per rule; the host sends the merged config.
type Connection struct {
	ID         string
	BaseURL    string
	APIKey     string
	Supports4K bool
	// AutoApprove approves the HolyArrs ask when HolyArrs left it waiting:
	// Silo has already approved the request. It is approval_mode silo; off,
	// HolyArrs' admins approve in HolyArrs.
	AutoApprove bool
	// HDQuality and FourKQuality are the HolyArrs quality line ids HD and
	// 4K targets are asked in.
	HDQuality    string
	FourKQuality string
	// PickRules holds the Pick rules id HD asks of each kind are approved
	// with; 0 (or absent) leaves HolyArrs' request settings.
	PickRules map[string]int64
	// LibraryFolders holds the Library folder asks of each kind are approved
	// into; 0 (or absent) leaves HolyArrs' request settings and storage groups.
	LibraryFolders map[string]int64

	// choosers holds the raw "chosen by" selects.
	choosers map[string]any
	// fieldErrs holds config values that are present but malformed.
	fieldErrs map[string]string
}

// connectionFromRouter parses a host-supplied RouterConnection. Absent fields
// take the manifest defaults (approval in Silo, standard and 4k lines), so a
// connection saved before a field existed behaves as the form shows it.
func connectionFromRouter(c *pluginv1.RouterConnection) Connection {
	conn := Connection{
		ID:             c.GetId(),
		BaseURL:        strings.TrimSpace(c.GetBaseUrl()),
		APIKey:         c.GetApiKey(),
		AutoApprove:    true,
		HDQuality:      holyarrs.QualityStandard,
		FourKQuality:   holyarrs.QualityFourK,
		PickRules:      map[string]int64{},
		LibraryFolders: map[string]int64{},
		choosers:       map[string]any{},
		fieldErrs:      map[string]string{},
	}
	cfg := c.GetConfig()
	if cfg == nil {
		return conn
	}
	m := cfg.AsMap()
	conn.Supports4K = boolField(m, keySupports4K, false, conn.fieldErrs)
	conn.AutoApprove = approvalField(m, conn.fieldErrs)
	conn.HDQuality = qualityField(m, keyHDQuality, holyarrs.QualityStandard, conn.fieldErrs)
	conn.FourKQuality = qualityField(m, keyFourKQuality, holyarrs.QualityFourK, conn.fieldErrs)
	for _, f := range pickRulesFields {
		if id := idField(m, f.key, "a HolyArrs Pick rules id", conn.fieldErrs); id > 0 {
			conn.PickRules[f.kind] = id
		}
	}
	for _, f := range libraryFolderFields {
		if id := idField(m, f.key, "a HolyArrs Library folder id", conn.fieldErrs); id > 0 {
			conn.LibraryFolders[f.kind] = id
		}
	}
	for _, f := range chooserFields {
		if v, ok := m[f]; ok {
			conn.choosers[f] = v
		}
	}
	return conn
}

// approvalField reads approval_mode and reports whether Silo approves.
// Absent or empty means Silo, the form's default. The older auto_approve
// switch is not read: approval_mode is the only input.
func approvalField(m map[string]any, errs map[string]string) bool {
	switch v := m[keyApprovalMode].(type) {
	case nil:
		return true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case approvalSilo, "":
			return true
		case approvalHolyArrs:
			return false
		}
	}
	errs[keyApprovalMode] = fmt.Sprintf("%s must be %q or %q", keyApprovalMode, approvalSilo, approvalHolyArrs)
	return true
}

// idField reads a Pick rules or Library folder select: "default", empty or
// absent is 0; otherwise a positive id. The admin form stores select values
// as strings; a number is accepted for configs written through the API.
func idField(m map[string]any, key, what string, errs map[string]string) int64 {
	switch v := m[key].(type) {
	case nil:
		return 0
	case string:
		s := strings.TrimSpace(v)
		if s == "" || strings.EqualFold(s, pickRulesDefault) {
			return 0
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
			return n
		}
	case float64:
		if v > 0 && v == math.Trunc(v) && v <= math.MaxInt32 {
			return int64(v)
		}
	}
	errs[key] = fmt.Sprintf("%s must be %q or %s", key, pickRulesDefault, what)
	return 0
}

// isHD reports whether an ask is for the main (HD) copy: not a 4K ask, not
// in the connection's 4K line, and not made for Silo's 4K tier (tier4K), so a
// custom line used for 4K never counts as HD.
func (c Connection) isHD(a *holyarrs.Ask, tier4K bool) bool {
	return !tier4K && !a.FourK && !(c.Supports4K && a.Quality == c.FourKQuality)
}

// PickRulesFor returns the Pick rules an ask is approved with: the
// connection's choice for the ask's kind, for HD asks only. 4K asks keep
// HolyArrs' 4K rules.
func (c Connection) PickRulesFor(a *holyarrs.Ask, tier4K bool) int64 {
	if !c.isHD(a, tier4K) {
		return 0
	}
	return c.PickRules[a.Kind]
}

// ApproveFor returns the body an ask is approved with: the Pick rules and the
// Library folder for its kind, for HD asks only. HolyArrs gives a folder sent
// with the approval precedence over its own 4K folder, so a 4K ask gets none
// and lands where HolyArrs' 4K settings say.
func (c Connection) ApproveFor(a *holyarrs.Ask, tier4K bool) holyarrs.ApproveBody {
	if !c.isHD(a, tier4K) {
		return holyarrs.ApproveBody{}
	}
	return holyarrs.ApproveBody{PickRulesID: c.PickRules[a.Kind], LibraryFolderID: c.LibraryFolders[a.Kind]}
}

// boolField reads a switch. The admin form stores booleans; "true"/"false"
// strings are accepted for configs written through the API.
func boolField(m map[string]any, key string, def bool, errs map[string]string) bool {
	switch v := m[key].(type) {
	case nil:
		return def
	case bool:
		return v
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true":
			return true
		case "false":
			return false
		case "":
			return def
		}
	}
	errs[key] = fmt.Sprintf("%s must be true or false", key)
	return def
}

// qualityField reads a quality line id. Empty keeps the default.
func qualityField(m map[string]any, key, def string, errs map[string]string) string {
	switch v := m[key].(type) {
	case nil:
		return def
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return def
		}
		if !validQualityID(s) {
			errs[key] = fmt.Sprintf("%s: %q is not a HolyArrs quality id (standard, 4k or own-…)", key, s)
			return def
		}
		return s
	}
	errs[key] = fmt.Sprintf("%s must be a HolyArrs quality id", key)
	return def
}

// validQualityID accepts HolyArrs' line ids: the built-in standard and 4k,
// and own- with 1 to 20 lowercase letters or digits (requests.ownLine).
func validQualityID(id string) bool {
	if id == holyarrs.QualityStandard || id == holyarrs.QualityFourK {
		return true
	}
	rest, ok := strings.CutPrefix(id, holyarrs.OwnQualityPrefix)
	if !ok || rest == "" || len(rest) > 20 {
		return false
	}
	for _, c := range rest {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// QualityFor returns the HolyArrs line a Silo tier is asked in.
func (c Connection) QualityFor(is4k bool) string {
	if is4k {
		return c.FourKQuality
	}
	return c.HDQuality
}

// FieldErrors checks the config on its own, without HolyArrs: malformed
// values, and lines that cannot serve their tier. The 4K line must be a copy
// kept apart from the main one (4k or an owner line), and the HD line must not
// be the 4K line, or HD and 4K requests would land on the same copy.
func (c Connection) FieldErrors() map[string]string {
	out := map[string]string{}
	for k, v := range c.fieldErrs {
		out[k] = v
	}
	if _, bad := out[keyHDQuality]; !bad && c.HDQuality == holyarrs.QualityFourK {
		out[keyHDQuality] = "hd_quality cannot be the 4K line; pick the line HD requests are asked in"
	}
	if _, bad := out[keyFourKQuality]; !bad && c.Supports4K && c.FourKQuality == holyarrs.QualityStandard {
		out[keyFourKQuality] = "fourk_quality cannot be the standard line: 4K requests would be asked as the main HD copy"
	}
	if _, bad := out[keyFourKQuality]; !bad && c.Supports4K && c.FourKQuality == c.HDQuality {
		out[keyFourKQuality] = "fourk_quality must differ from hd_quality"
	}
	maps.Copy(out, chooser.FieldErrors(c.choosers, chooserFields...))
	if !c.AutoApprove {
		for _, f := range pickRulesFields {
			if _, bad := out[f.key]; !bad && c.PickRules[f.kind] > 0 {
				out[f.key] = f.key + " is applied when Silo approves the request; set approval to Silo or set it to HolyArrs default"
			}
		}
		for _, f := range libraryFolderFields {
			if _, bad := out[f.key]; !bad && c.LibraryFolders[f.kind] > 0 {
				out[f.key] = f.key + " is applied when Silo approves the request; set approval to Silo or set it to HolyArrs default"
			}
		}
		for field, msg := range chooser.RequireAdmin(c.choosers,
			"with approval in HolyArrs, HolyArrs' admins pick this in HolyArrs; set it to Admin or set approval to Silo",
			chooserFields...) {
			if _, bad := out[field]; !bad {
				out[field] = msg
			}
		}
	}
	return out
}

// errBaseURL is the reason a base URL is unusable.
var errBaseURL = errors.New("base URL must be an http:// or https:// address without credentials, query or fragment")

// checkBaseURL validates the connection's base URL: http or https, a host,
// and no user info, query or fragment (credentials go in the API key field).
func checkBaseURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errBaseURL
	}
	return nil
}
