package arrrouter

import (
	"context"
	"fmt"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httpclient"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/arr"
	"github.com/grtn91/silo-plugins-requests-every-arr/internal/chooser"
)

// The "chosen by" selects of the two settings a requester or an approving
// admin may pick for one request.
const (
	profileChooserField = "quality_profile_chosen_by"
	folderChooserField  = "root_folder_chosen_by"
)

// chooserErrors checks the connection's chooser selects.
func chooserErrors(c *pluginv1.RouterConnection) map[string]string {
	cfg := map[string]any{}
	if c.GetConfig() != nil {
		cfg = c.GetConfig().AsMap()
	}
	return chooser.FieldErrors(cfg, profileChooserField, folderChooserField)
}

// checkPicks re-checks a quality profile or root folder someone other than the
// saving admin picked for this request against what the server offers now, so
// a stale pick fails the target with a clear message instead of an arr error.
// Settings the admin saved, and anime overrides that replaced the pick, are
// not checked again.
func checkPicks(ctx context.Context, pt arr.PlannedTarget, in arr.Instance) error {
	profilePicked := arr.StringOption(in.Options, profileChooserField, chooser.Admin) != chooser.Admin &&
		in.QualityProfileID != nil && !(pt.IsAnime && in.AnimeQualityProfileID != nil)
	folderPicked := arr.StringOption(in.Options, folderChooserField, chooser.Admin) != chooser.Admin &&
		in.RootFolder != "" && !(pt.IsAnime && in.AnimeRootFolder != "")
	if !profilePicked && !folderPicked {
		return nil
	}
	client := httpclient.New(in.BaseURL, in.APIKeyRef, nil)
	if profilePicked {
		profiles, err := arr.ListQualityProfiles(ctx, client)
		if err != nil {
			return fmt.Errorf("could not check the chosen quality profile: %w", err)
		}
		found := false
		for _, p := range profiles {
			found = found || p.ID == *in.QualityProfileID
		}
		if !found {
			return fmt.Errorf("the chosen quality profile (id %d) no longer exists on this %s server", *in.QualityProfileID, arr.KindLabel(in.Kind))
		}
	}
	if folderPicked {
		folders, err := arr.ListRootFolders(ctx, client)
		if err != nil {
			return fmt.Errorf("could not check the chosen root folder: %w", err)
		}
		found := false
		for _, f := range folders {
			found = found || f.Path == in.RootFolder
		}
		if !found {
			return fmt.Errorf("the chosen root folder %q no longer exists on this %s server", in.RootFolder, arr.KindLabel(in.Kind))
		}
	}
	return nil
}
