// Enable the wazero threads feature: the WASM build of sqlite-vec uses atomic
// instructions and must be configured before any connection opens (sqlite3.RuntimeConfig is a global set-once variable).
package store

import (
	"github.com/ncruces/go-sqlite3"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

func init() {
	features := api.CoreFeaturesV2.SetEnabled(experimental.CoreFeaturesThreads, true)
	sqlite3.RuntimeConfig = wazero.NewRuntimeConfig().WithCoreFeatures(features)
}
