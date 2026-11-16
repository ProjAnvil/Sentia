// adoptlegacy.go: the one-shot startup adoption of the legacy ./data
// directory into the default data dir (platform hardening spec §1). The
// default DataDir moved from ./data to ~/.sentia (D6); a user with a legacy
// instance booted an EMPTY default-root instance — the data "disappeared"
// while still sitting in ./data. Adoption closes that gap at process start,
// BEFORE any store opens, so the moved sentia.db/.secret_key are the ones the
// boot continues with.
//
// Trigger — all three conditions must hold, any miss keeps the status quo:
//
//  1. the resolved startup DataDir IS DefaultDataDir() (a --data / SENTIA_DATA
//     override is an explicit choice: e2e/CI and deliberate roots are untouched);
//  2. the target has NO sentia.db yet (an existing instance there is not
//     "empty" and must never be merged over);
//  3. the process CWD holds ./data/sentia.db (the sentinel of a legacy
//     instance — a bare ./data without a DB is not one).
//
// The move reuses MoveTree (the D7 machinery: rename fast path, cross-volume
// copy+verify+delete) per TOP-LEVEL entry — everything in ./data moves
// (sentia.db, .secret_key, embedlab-cache, repos/, scv/, materials.vg, ...),
// not just the storage-migrate subtree list — so pre-existing target entries
// coexist: an entry whose destination already exists is SKIPPED (the target
// keeps its version, the legacy twin stays put — no clobber, no merge).
// sentia.db itself is moved LAST: it is the adoption sentinel, so a mid-move
// failure leaves it in ./data and the next boot retries the adoption.
// Failures are per-entry fail-fast with no rollback (moved entries stay
// moved, the failed entry's source stays intact — the same D7 ruling) and
// are returned as errors for the caller to Fatal on: never a silently-empty
// instance. The legacy ./data directory itself is left behind as an empty
// shell.
package server

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

// sentiaDBFile is the store file name — the single-instance sentinel both for
// the adoption target (an existing one means "not empty") and for the legacy
// ./data (its presence means "a real instance lives here").
const sentiaDBFile = "sentia.db"

// MaybeAdoptLegacyDataDir performs the one-shot startup adoption described in
// the package comment. It is exported for cmd/sentia, which must call it
// before opening any store (the moved database is the one the boot uses).
// Returns whether the adoption ran; a non-nil error means the adoption was
// attempted and failed mid-move (per-entry fail-fast, no rollback) and the
// caller must treat startup as failed.
func MaybeAdoptLegacyDataDir(resolvedDataDir string) (bool, error) {
	// Condition 1: only the default root adopts. The degenerate fallback
	// DefaultDataDir() == "./data" self-disqualifies below (conditions 2 and
	// 3 then probe the same sentia.db path and cannot both hold).
	if resolvedDataDir != DefaultDataDir() {
		return false, nil
	}
	// Condition 2: no instance at the target. A stat error other than
	// not-exists cannot prove absence — surface it instead of guessing.
	targetDB := filepath.Join(resolvedDataDir, sentiaDBFile)
	if _, err := os.Stat(targetDB); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("adopt legacy data dir: stat %s: %w", targetDB, err)
	}
	// Condition 3: a legacy instance sentinel under the process CWD.
	cwd, err := os.Getwd()
	if err != nil {
		return false, fmt.Errorf("adopt legacy data dir: %w", err)
	}
	legacy := filepath.Join(cwd, "data")
	legacyDB := filepath.Join(legacy, sentiaDBFile)
	if _, err := os.Stat(legacyDB); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("adopt legacy data dir: stat %s: %w", legacyDB, err)
	}
	entries, err := os.ReadDir(legacy)
	if err != nil {
		return false, fmt.Errorf("adopt legacy data dir: read %s: %w", legacy, err)
	}
	if err := os.MkdirAll(resolvedDataDir, 0o755); err != nil {
		return false, fmt.Errorf("adopt legacy data dir: create %s: %w", resolvedDataDir, err)
	}
	// sentia.db moves last: it is the sentinel this very function probes, so
	// until it lands a failed adoption stays retryable on the next boot.
	var dbEntry os.DirEntry
	for _, e := range entries {
		if e.Name() == sentiaDBFile {
			dbEntry = e
			continue
		}
		if err := moveLegacyEntry(legacy, resolvedDataDir, e); err != nil {
			return false, err
		}
	}
	if dbEntry != nil {
		if err := moveLegacyEntry(legacy, resolvedDataDir, dbEntry); err != nil {
			return false, err
		}
	}
	log.Printf("adopted legacy data directory ./data → %s", resolvedDataDir)
	return true, nil
}

// moveLegacyEntry moves one top-level legacy entry into the target. An entry
// whose destination already exists is skipped entirely (pre-existing target
// files coexist with the adopted instance; MoveTree would refuse or clobber
// otherwise). Progress is not reported: adoption is a synchronous startup
// step with a single log line on success.
func moveLegacyEntry(legacy, target string, e os.DirEntry) error {
	dst := filepath.Join(target, e.Name())
	if _, err := os.Lstat(dst); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("adopt legacy data dir: stat %s: %w", dst, err)
	}
	if err := MoveTree(filepath.Join(legacy, e.Name()), dst, nil); err != nil {
		return fmt.Errorf("adopt legacy data dir: %w", err)
	}
	return nil
}
