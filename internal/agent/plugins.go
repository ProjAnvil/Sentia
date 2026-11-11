// plugins.go 实现执行前插件物化:market/git 插件按 pin 的 rev 克隆检出
// 到 <pluginsDir>/<name>@<rev>,local 插件原地校验;兼容 Claude Code /
// MindForge marketplace 目录格式(.claude-plugin/plugin.json + skills/)。
package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sentia/internal/gitutil"
	"sentia/internal/model"
)

// 物化出的插件仓内写入的本地 git identity(环境无全局 identity 时
// checkout/后续 commit 仍可用)。
const (
	agentGitUser  = "sentia-agent"
	agentGitEmail = "agent@sentia.local"
)

// MaterializedPlugin 是一个已就位、可直接注入执行器的插件。
type MaterializedPlugin struct {
	Name string // 插件名
	Rev  string // pin 的 rev(market/git 项;local 项通常为空)
	Path string // 插件目录绝对路径(market/git 为物化目录,local 为原路径)
}

// MaterializePlugins 把 items 逐个物化到 pluginsDir 下并校验 plugin.json:
//   - market/git 项:目标 <pluginsDir>/<name>@<rev>;目标已存在且 plugin.json
//     在位则跳过克隆(幂等);否则 CloneOrPull(浅克隆,token 空即无认证,
//     URL 由调用方解析自 RegistryID,经 PluginItem.GitURL 传入)→ 写本地
//     git identity → shell git checkout rev。
//   - local 项:不复制,直接校验 GitURL 指向的本地目录。
//
// 任一插件失败即整体失败(错误含插件名)。物化函数不查库,registry 解析
// 由调用方(T7 runner / T9 handler)完成。
//
// 调用前提:同一 pluginsDir 的物化必须串行(v1 由单 runner 串行执行任务
// 保证);并发调用需调用方自行加锁。
func MaterializePlugins(pluginsDir string, items []model.PluginItem) ([]MaterializedPlugin, error) {
	out := make([]MaterializedPlugin, 0, len(items))
	for _, it := range items {
		p, err := materializeOne(pluginsDir, it)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// materializeOne 物化单个插件项。
func materializeOne(pluginsDir string, it model.PluginItem) (MaterializedPlugin, error) {
	if it.Name == "" {
		return MaterializedPlugin{}, fmt.Errorf("plugin entry missing name, cannot materialize")
	}
	if err := safePathSegment(it.Name); err != nil {
		return MaterializedPlugin{}, fmt.Errorf("plugin %s has invalid name: %w", it.Name, err)
	}

	switch it.SourceType {
	case "local":
		if it.GitURL == "" {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s missing local path (GitURL required for local entries)", it.Name)
		}
		if err := ValidatePluginDir(it.GitURL); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s verification failed: %w", it.Name, err)
		}
		return MaterializedPlugin{Name: it.Name, Rev: it.Rev, Path: it.GitURL}, nil

	case "market", "git":
		if it.GitURL == "" {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s missing GitURL (required for %s entries, expected to be resolved by registry)", it.Name, it.SourceType)
		}
		if it.Rev == "" {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s missing rev pin, cannot materialize", it.Name)
		}
		if err := safePathSegment(it.Rev); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s has invalid rev %s: %w", it.Name, it.Rev, err)
		}

		target := filepath.Join(pluginsDir, fmt.Sprintf("%s@%s", it.Name, it.Rev))
		if fi, err := os.Stat(target); err == nil && fi.IsDir() && ValidatePluginDir(target) == nil {
			// 已物化且 plugin.json 在位:跳过克隆,保持幂等。
			return MaterializedPlugin{Name: it.Name, Rev: it.Rev, Path: target}, nil
		}

		if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s failed to create directory %s: %w", it.Name, pluginsDir, err)
		}
		// 浅克隆/拉取(纯 go-git);token 语义由 URL 侧承载,此处传空。
		if err := gitutil.CloneOrPull(target, it.GitURL, ""); err != nil {
			// 克隆/拉取中途失败会在 target 留下残缺仓(或残留的坏目录),
			// 下次重试走 pull 分支 PlainOpen 报错、不可自愈——清掉残留,
			// 让下次从干净 clone 开始。只清理本次物化失败的 target;幂等
			// 跳过与已成功目录不走此路径。
			if rmErr := os.RemoveAll(target); rmErr != nil {
				return MaterializedPlugin{}, fmt.Errorf("plugin %s clone failed: %w (cleanup of leftover directory %s also failed: %v)", it.Name, err, target, rmErr)
			}
			return MaterializedPlugin{}, fmt.Errorf("plugin %s clone failed: %w", it.Name, err)
		}
		// 无全局 identity 的环境需要 local config 才能 checkout/后续 commit。
		if _, err := runGit(target, "config", "user.name", agentGitUser); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s failed to set git identity: %w", it.Name, err)
		}
		if _, err := runGit(target, "config", "user.email", agentGitEmail); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s failed to set git identity: %w", it.Name, err)
		}
		// checkout pin 的 rev(commit hash / tag / branch)。
		if _, err := runGit(target, "checkout", it.Rev); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s failed to checkout rev %s: %w", it.Name, it.Rev, err)
		}
		if err := ValidatePluginDir(target); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s verification failed: %w", it.Name, err)
		}
		return MaterializedPlugin{Name: it.Name, Rev: it.Rev, Path: target}, nil

	default:
		return MaterializedPlugin{}, fmt.Errorf("plugin %s source type %q unsupported (must be market|git|local)", it.Name, it.SourceType)
	}
}

// safePathSegment 拒绝含路径分隔符或 "." / ".." 的段,防止插件名/rev 逃出
// pluginsDir(name@rev 直接拼进路径)。
func safePathSegment(seg string) error {
	if seg == "." || seg == ".." || strings.ContainsAny(seg, `/\`) {
		return fmt.Errorf("%q is not usable as a path segment", seg)
	}
	return nil
}

// ValidatePluginDir 校验目录是合法的 Claude Code / MindForge 插件:
// .claude-plugin/plugin.json 存在、JSON 可解析且 name 非空。
func ValidatePluginDir(path string) error {
	manifestPath := filepath.Join(path, ".claude-plugin", "plugin.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", manifestPath, err)
	}
	var manifest struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("failed to parse %s: %w", manifestPath, err)
	}
	if manifest.Name == "" {
		return fmt.Errorf("%s missing non-empty name", manifestPath)
	}
	return nil
}
