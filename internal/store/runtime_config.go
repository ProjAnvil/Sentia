// 启用 wazero threads 特性：sqlite-vec 的 WASM 构建使用原子指令，
// 需在打开任何连接前配置（sqlite3.RuntimeConfig 是全局变量，只允许设置一次）。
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
