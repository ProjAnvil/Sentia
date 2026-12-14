package model

import (
	"fmt"
	"strings"
)

type ReleaseItem struct {
	Text  string `json:"text"`
	Blank bool   `json:"blank"`
}

type ReleaseChecklist map[string]ReleaseItem

var ReleaseKeys = []string{
	"version", "scope", "window", "owner", "config",
	"network", "middleware", "cache_access", "database_access",
	"tables", "cache_data", "pre_scripts", "deploy", "post_scripts", "observe", "verify", "rollback",
}

var releaseLabels = map[string]string{
	"version": "版本 / Version", "scope": "发布范围 / Scope", "window": "发布窗口 / Window", "owner": "负责人 / Owner",
	"config":  "配置项 / Configuration",
	"network": "权限申请 · 网络 / Network access", "middleware": "权限申请 · 中间件 / Middleware access",
	"cache_access": "权限申请 · 缓存 / Cache access", "database_access": "权限申请 · 数据库 / Database access",
	"tables": "数据准备 · 库表 / Database & table preparation", "cache_data": "数据准备 · 缓存 / Cache preparation",
	"pre_scripts": "发布前脚本 / Pre-deployment scripts", "deploy": "发布 / Progressive rollout",
	"post_scripts": "发布后脚本 / Post-deployment scripts", "observe": "发布后观测 / Monitoring & bake time",
	"verify": "验证 / Health checks", "rollback": "回滚 / Stop criteria & recovery",
}

func (c ReleaseChecklist) Validate() error {
	var missing []string
	for _, key := range ReleaseKeys {
		item := c[key]
		if (strings.TrimSpace(item.Text) != "") == item.Blank {
			missing = append(missing, releaseLabels[key])
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("请填写或明确留空 / Fill in or explicitly leave blank: %s", strings.Join(missing, ", "))
	}
	return nil
}

// ChecklistMarkdown includes unresolved fields for historical records, never treating absence as consent.
func (r Release) ChecklistMarkdown() string {
	var out strings.Builder
	for _, key := range ReleaseKeys {
		item, ok := r.Checklist[key]
		if !ok {
			switch key {
			case "version":
				item.Text = r.Version
			case "rollback":
				item.Text = r.RollbackNote
			}
		}
		text := strings.TrimSpace(item.Text)
		if item.Blank {
			text = "明确留空 / Intentionally blank"
		} else if text == "" {
			text = "待填写 / Not provided"
		}
		fmt.Fprintf(&out, "### %s\n\n%s\n\n", releaseLabels[key], text)
	}
	return out.String()
}
