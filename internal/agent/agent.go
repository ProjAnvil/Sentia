// Package agent 实现执行层代理(Agent)的工作区与 git 操作:基于 git
// worktree 的特性分支隔离、变更统计与分支推送。
//
// go-git v5 不支持 worktree 创建,本包全部通过 shell 出系统 git
// (exec.Command)实现;每条命令带 60s 超时并设置 GIT_TERMINAL_PROMPT=0
// 防止交互式提示挂死。go-git 封装(克隆/HEAD)见 internal/gitutil。
package agent

import (
	"fmt"
	"time"
)

// BranchPrefix 是 agent 下发工作分支的统一前缀。
const BranchPrefix = "sentia/feature-"

// BranchName 返回 featureID 对应的下发分支名:sentia/feature-{fid}-{unix秒}。
func BranchName(featureID int64) string {
	return fmt.Sprintf("%s%d-%d", BranchPrefix, featureID, time.Now().Unix())
}
