package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"sentia/internal/model"
)

// Worktree inspection (2026-11-22): classify every directory under
// <storageRoot>/agent/worktrees by its pipeline row — the disk-side counterpart of
// sweepWorktrees (which acts from the DB side). "Unused for N days" is derived from
// the PIPELINE's terminal time, not directory mtimes: a worktree's own timestamps lie
// (deep writes never bump the parent dir, atime is unreliable under noatime/APFS, and
// a live-but-idle pipeline's heartbeat is the server's sweep business, not the
// filesystem's). Classification:
//
//	live    — pipeline row exists and is non-terminal (queued..reporting, paused):
//	          the worktree may still be resumed/retried; never touched.
//	idle    — pipeline is terminal and finished_at is older than the retention window:
//	          safe to remove (the branch survives in the main repo / remote).
//	orphan  — no pipeline row for the directory's id (row deleted, DB wiped, crash):
//	          nothing references it; safe to remove.
//	foreign — directory name is not a pipeline id (a human placed it there); never touched.
type WorktreeScanRow struct {
	Dir        string
	PipelineID int64
	Kind       string // live | idle | orphan | foreign
	Detail     string
}

// ScanWorktrees classifies every entry under root (the <storageRoot>/agent/worktrees
// dir). retentionDays <= 0 keeps every terminal worktree classified as live-with-detail
// (the manual-inspection mode: nothing is ever "idle").
func ScanWorktrees(st RunStore, root string, retentionDays int) []WorktreeScanRow {
	rows := []WorktreeScanRow{}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return rows
		}
		return append(rows, WorktreeScanRow{Dir: root, Kind: "foreign", Detail: "read dir: " + err.Error()})
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		row := WorktreeScanRow{Dir: dir}
		if !e.IsDir() {
			row.Kind, row.Detail = "foreign", "not a directory"
			rows = append(rows, row)
			continue
		}
		id, err := strconv.ParseInt(e.Name(), 10, 64)
		if err != nil || id <= 0 {
			row.Kind, row.Detail = "foreign", "name is not a pipeline id"
			rows = append(rows, row)
			continue
		}
		row.PipelineID = id
		p, err := st.GetPipeline(id)
		switch {
		case err != nil || p == nil:
			row.Kind, row.Detail = "orphan", "no pipeline row"
		case !isTerminalPipeline(p.Status):
			row.Kind, row.Detail = "live", "status "+p.Status
		case retentionDays > 0 && terminalBefore(p, cutoff):
			row.Kind = "idle"
			row.Detail = fmt.Sprintf("terminal %s since %s", p.Status, terminalTime(p).Format("2006-01-02"))
		default:
			// terminal but inside the retention window (or retention disabled):
			// report as live with the reason — callers never remove "live".
			row.Kind, row.Detail = "live", fmt.Sprintf("terminal %s inside retention window", p.Status)
		}
		rows = append(rows, row)
	}
	return rows
}

// PruneScannedWorktrees removes the idle and orphan rows of a ScanWorktrees result
// (live/foreign untouched) and returns how many were removed. Errors are collected per
// row so one broken worktree never stops the rest.
func PruneScannedWorktrees(rows []WorktreeScanRow) (removed int, errs []string) {
	for _, r := range rows {
		if r.Kind != "idle" && r.Kind != "orphan" {
			continue
		}
		if err := RemoveWorktree(&Worktree{Dir: r.Dir}, true); err != nil {
			// A worktree whose git plumbing is gone can still be rm'd as a plain dir.
			if rmErr := os.RemoveAll(r.Dir); rmErr != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", r.Dir, err))
				continue
			}
		}
		removed++
	}
	return removed, errs
}

func isTerminalPipeline(status string) bool {
	switch status {
	case "success", "failed", "cancelled", "rejected":
		return true
	}
	return false
}

// terminalTime is the pipeline's end time (finished_at; zero falls back to created_at —
// terminal rows always write finished_at, the fallback only guards hand-edited rows).
func terminalTime(p *model.AgentPipeline) time.Time {
	if !p.FinishedAt.IsZero() {
		return p.FinishedAt
	}
	return p.CreatedAt
}

func terminalBefore(p *model.AgentPipeline, cutoff time.Time) bool {
	return terminalTime(p).UTC().Before(cutoff)
}

// HumanSummarize renders scan rows as aligned CLI lines (English: CLI surface, the
// lint gate's Han rule for comments does not apply to runtime strings but the CLI
// stays English like every other subcommand).
func HumanSummarize(rows []WorktreeScanRow) string {
	if len(rows) == 0 {
		return "no worktree directories"
	}
	counts := map[string]int{}
	var b strings.Builder
	for _, r := range rows {
		counts[r.Kind]++
		id := "-"
		if r.PipelineID > 0 {
			id = strconv.FormatInt(r.PipelineID, 10)
		}
		fmt.Fprintf(&b, "%-7s id=%-6s %s (%s)\n", r.Kind, id, r.Dir, r.Detail)
	}
	fmt.Fprintf(&b, "total=%d live=%d idle=%d orphan=%d foreign=%d",
		len(rows), counts["live"], counts["idle"], counts["orphan"], counts["foreign"])
	return b.String()
}
