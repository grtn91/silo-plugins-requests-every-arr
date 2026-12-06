package seerrrouter

import (
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/chooser"
	"github.com/grtn91/silo-plugins-requests-every-arr/internal/seerr"
)

// keyApprovalMode says who approves: Silo (requests reach Seerr approved:
// the API key's admin, or mapped users with auto-approve) or Seerr's own
// admins (mapped users without auto-approve, so requests wait in Seerr).
const keyApprovalMode = "approval_mode"

// The approval modes.
const (
	approvalSilo  = "silo"
	approvalSeerr = "seerr"
)

// chooserFields are the "chosen by" selects of the settings a requester or an
// approving admin may pick for one request (Silo requester options).
var chooserFields = []string{
	"radarr_profile_chosen_by", "radarr_folder_chosen_by",
	"sonarr_profile_chosen_by", "sonarr_folder_chosen_by",
}

// Destination config keys. For each media type they name the Seerr
// Radarr/Sonarr server a request goes to, and the quality profile and root
// folder it gets there. Unset, empty or "default" leaves Seerr's own choice.
// A Silo route can override any of them per rule. The 4K keys apply to the
// 4K request of a connection whose Seerr has a separate 4K server.
const (
	keyRadarrServer       = "radarr_server_id"
	keyRadarrProfile      = "radarr_profile_id"
	keyRadarrRootFolder   = "radarr_root_folder"
	keyRadarr4KServer     = "radarr_4k_server_id"
	keyRadarr4KProfile    = "radarr_4k_profile_id"
	keyRadarr4KRootFolder = "radarr_4k_root_folder"
	keySonarrServer       = "sonarr_server_id"
	keySonarrProfile      = "sonarr_profile_id"
	keySonarrRootFolder   = "sonarr_root_folder"
	keySonarr4KServer     = "sonarr_4k_server_id"
	keySonarr4KProfile    = "sonarr_4k_profile_id"
	keySonarr4KRootFolder = "sonarr_4k_root_folder"
)

// keySupports4K is the switch that says the Seerr has a separate 4K Radarr or
// Sonarr. On: each quality tier is its own Seerr request, and the 4K one goes
// to the 4K server. Off: a title is one standard request and its quality
// profile decides the resolution. Silo reads the key too: off, it does not
// ask the connection for a 2160p copy on its own.
const keySupports4K = "supports_4k"

// seerrDefault is the select value for "Seerr default": send nothing and let
// Seerr decide. It is not empty because Silo's route editor cannot show a
// select option whose value is empty.
const seerrDefault = "default"

// serviceFields names the destination keys of one Seerr service kind and
// tier.
type serviceFields struct {
	Kind string // seerr.ServiceRadarr | seerr.ServiceSonarr
	// Is4K marks the keys of the 4K request, which goes to a server Seerr
	// marks as 4K.
	Is4K       bool
	Server     string
	Profile    string
	RootFolder string
}

// keys lists the service's config keys in form order.
func (f serviceFields) keys() []string {
	return []string{f.Server, f.Profile, f.RootFolder}
}

// services lists every service kind's and tier's destination keys, in form
// order.
var services = []serviceFields{
	{seerr.ServiceRadarr, false, keyRadarrServer, keyRadarrProfile, keyRadarrRootFolder},
	{seerr.ServiceRadarr, true, keyRadarr4KServer, keyRadarr4KProfile, keyRadarr4KRootFolder},
	{seerr.ServiceSonarr, false, keySonarrServer, keySonarrProfile, keySonarrRootFolder},
	{seerr.ServiceSonarr, true, keySonarr4KServer, keySonarr4KProfile, keySonarr4KRootFolder},
}

// serviceFor returns the destination keys for a Seerr media type
// ("movie" | "tv") and tier.
func serviceFor(mediaType string, is4k bool) serviceFields {
	kind := seerr.ServiceRadarr
	if mediaType == "tv" {
		kind = seerr.ServiceSonarr
	}
	for _, f := range services {
		if f.Kind == kind && f.Is4K == is4k {
			return f
		}
	}
	panic("unreachable: every kind and tier has destination keys")
}

// servicesOf lists the services a connection uses: the 4K ones only when its
// Seerr has a separate 4K server.
func servicesOf(conn Connection) []serviceFields {
	var out []serviceFields
	for _, f := range services {
		if !f.Is4K || conn.Supports4K {
			out = append(out, f)
		}
	}
	return out
}

// Connection is the per-call Seerr connection: base URL + API key (host chrome)
// plus plugin_config fields.
type Connection struct {
	ID      string
	BaseURL string
	APIKey  string

	// Supports4K says the Seerr has a separate 4K Radarr or Sonarr, so each
	// quality tier is its own Seerr request.
	Supports4K bool

	Mapped            bool // requester_mode == "mapped"
	RequireMappedUser bool // mapped + can't map -> fail the request (else admin fallback)
	AutoApprove       bool // grant AUTO_APPROVE (and its 4K twin) to mapped users

	// ApprovalInSeerr leaves approval to Seerr's admins: mapped users are
	// created without auto-approve, and a requester that cannot be mapped
	// fails the request rather than fall back to the (auto-approving) admin.
	ApprovalInSeerr bool

	// choosers holds the raw "chosen by" selects; fieldErrs config values
	// that are present but malformed.
	choosers  map[string]any
	fieldErrs map[string]string

	// Destination holds the raw destination values, keyed by config key.
	// Absent, empty or "default" means Seerr's own choice.
	Destination map[string]any
}

// connectionFromRouter parses a host-supplied RouterConnection. base_url and
// api_key are chrome; the remaining fields come from the config struct.
func connectionFromRouter(c *pluginv1.RouterConnection) Connection {
	conn := Connection{
		ID:          c.GetId(),
		BaseURL:     c.GetBaseUrl(),
		APIKey:      c.GetApiKey(),
		Destination: map[string]any{},
		AutoApprove: true,
		choosers:    map[string]any{},
		fieldErrs:   map[string]string{},
	}
	if cfg := c.GetConfig(); cfg != nil {
		m := cfg.AsMap()
		if v, ok := m["requester_mode"].(string); ok {
			conn.Mapped = v == "mapped"
		}
		conn.RequireMappedUser, _ = m["require_mapped_user"].(bool)
		conn.ApprovalInSeerr = approvalInSeerr(m, conn.Mapped, conn.fieldErrs)
		conn.AutoApprove = !conn.ApprovalInSeerr
		conn.Supports4K, _ = m[keySupports4K].(bool)
		for _, f := range chooserFields {
			if v, ok := m[f]; ok {
				conn.choosers[f] = v
			}
		}
		for _, f := range services {
			for _, key := range f.keys() {
				if v, ok := m[key]; ok {
					conn.Destination[key] = v
				}
			}
		}
	}
	return conn
}

// approvalInSeerr reads approval_mode. Without it, the older auto_approve
// switch decides: off in mapped mode meant Seerr's admins approve.
func approvalInSeerr(m map[string]any, mapped bool, errs map[string]string) bool {
	switch v := m[keyApprovalMode].(type) {
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case approvalSilo:
			return false
		case approvalSeerr:
			return true
		case "":
		default:
			errs[keyApprovalMode] = fmt.Sprintf("%s must be %q or %q", keyApprovalMode, approvalSilo, approvalSeerr)
			return false
		}
	case nil:
	default:
		errs[keyApprovalMode] = fmt.Sprintf("%s must be %q or %q", keyApprovalMode, approvalSilo, approvalSeerr)
		return false
	}
	auto, ok := m["auto_approve"].(bool)
	return mapped && ok && !auto
}

// FieldErrors checks the approval settings on their own: a known approval
// mode, approval in Seerr only with mapped requesters (requests sent as the
// API key's admin are approved at once), and "chosen by" selects that leave
// nothing to Silo's requesters or approvers when Seerr approves.
func (c Connection) FieldErrors() map[string]string {
	out := map[string]string{}
	maps.Copy(out, c.fieldErrs)
	maps.Copy(out, chooser.FieldErrors(c.choosers, chooserFields...))
	if !c.ApprovalInSeerr {
		return out
	}
	if !c.Mapped {
		out[keyApprovalMode] = "approval in Seerr needs requester mode Mapped: requests sent as the API key's admin are approved at once"
	}
	for field, msg := range chooser.RequireAdmin(c.choosers,
		"with approval in Seerr, Seerr's admins pick this in Seerr; set it to Admin or set approval to Silo",
		chooserFields...) {
		if _, bad := out[field]; !bad {
			out[field] = msg
		}
	}
	return out
}

// ServerID returns the Seerr server id configured under key: nil for Seerr's
// default, or an error when the value is not a whole number of 0 or more.
func (c Connection) ServerID(key string) (*int, error) {
	return parseID(c.Destination[key], "server")
}

// ProfileID returns the quality profile id configured under key: nil for the
// server's own profile, or an error when the value is not a whole number of 0
// or more.
func (c Connection) ProfileID(key string) (*int, error) {
	return parseID(c.Destination[key], "quality profile")
}

// RootFolder returns the root folder path configured under key: empty for the
// server's own folder, or an error when the value is not a path.
func (c Connection) RootFolder(key string) (string, error) {
	switch x := c.Destination[key].(type) {
	case nil:
		return "", nil
	case string:
		s := strings.TrimSpace(x)
		if strings.EqualFold(s, seerrDefault) {
			return "", nil
		}
		return s, nil
	default:
		return "", fmt.Errorf("%v is not a root folder path", x)
	}
}

// parseID reads an id select. The admin form stores select values as strings;
// a number is accepted too, for configs written through the API. what names
// the thing the id belongs to, for the error.
func parseID(v any, what string) (*int, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		s := strings.TrimSpace(x)
		if s == "" || strings.EqualFold(s, seerrDefault) {
			return nil, nil
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%q is not a Seerr %s id", x, what)
		}
		return &n, nil
	case float64:
		if x < 0 || x != math.Trunc(x) || x > math.MaxInt32 {
			return nil, fmt.Errorf("%v is not a Seerr %s id", x, what)
		}
		n := int(x)
		return &n, nil
	default:
		return nil, fmt.Errorf("%v is not a Seerr %s id", x, what)
	}
}
