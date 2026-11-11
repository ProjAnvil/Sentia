// Package agent implements the workspace and git operations of the execution-layer agent (Agent):
// feature-branch isolation based on git worktrees, change stats, and branch pushing.
//
// go-git v5 does not support worktree creation; this package shells out to the system git
// throughout (exec.Command); every command carries a 60s timeout and GIT_TERMINAL_PROMPT=0
// to prevent hangs on interactive prompts. The go-git wrappers (clone/HEAD) live in internal/gitutil.
package agent

import (
	"fmt"
	"time"
)

// BranchPrefix is the uniform prefix of agent dispatch branches.
const BranchPrefix = "sentia/feature-"

// BranchName returns the dispatch branch name for a featureID: sentia/feature-{fid}-{unix-seconds}.
func BranchName(featureID int64) string {
	return fmt.Sprintf("%s%d-%d", BranchPrefix, featureID, time.Now().Unix())
}
