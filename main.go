// Command silo-plugins-requests-every-arr is one Silo request_router.v1 plugin
// for Seerr, Radarr, Sonarr and HolyArrs: four capabilities served by one
// binary.
package main

import (
	_ "embed"

	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"

	"github.com/grtn91/silo-plugins-requests-every-arr/internal/dispatch"
)

var version string

//go:embed manifest.json
var manifestJSON []byte

func main() {
	runtime.ServeManifest(manifestJSON, version, runtime.CapabilityServers{
		RequestRouter: dispatch.New(),
	})
}
