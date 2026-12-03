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
// keeps its version, the legacy twin stays put — no clobber, no merge), with
// ONE deliberate exception (PH-T1 review): the vault key. .secret_key and
// sentia.db are a coupled pair — the moved database's encrypted columns are
// decryptable only under the legacy key — so when BOTH sides hold a key (a
// partial prior boot wrote a target key but fatal'd before any DB existed),
// the stale target key is renamed to .secret_key.pre-adopt.bak and the legacy
// key lands in its place. The pair itself moves LAST (key, then sentinel):
// sentia.db is the adoption sentinel, so a mid-move failure leaves it in
// ./data and the next boot retries the adoption; an already-occupied backup
// name cannot be resolved safely and hard-errors BEFORE anything moves.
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
	"os"
	"path/filepath"

	"sentia/internal/logx"
)

// sentiaDBFile is the store file name — the single-instance sentinel both for
// the adoption target (an existing one means "not empty") and for the legacy
// ./data (its presence means "a real instance lives here").
const sentiaDBFile = "sentia.db"

// secretKeyFile is the vault key file secrets.New writes at the data dir
// root (internal/secrets layout); a local constant keeps this package
// decoupled from the secrets constructor's path choice.
const secretKeyFile = ".secret_key"

// secretKeyBackupFile is the rename target for a stale pre-adoption vault
// key (PH-T1 review): the key and sentia.db are a coupled pair, so an
// adoption that finds a target key WITHOUT a target database replaces the
// stale key instead of skipping it — the old key survives here, readable.
const secretKeyBackupFile = ".secret_key.pre-adopt.bak"

// MaybeAdoptLegacyDataDir performs the one-shot startup adoption described in
// the package comment. It is exported for cmd/sentia, which must call it
// before opening any store (the moved database is the one the boot uses).
// Returns whether the adoption ran; a non-nil error means the adoption was
// attempted and failed mid-move (per-entry fail-fast, no rollback) and the
// caller must treat startup as failed.
func MaybeAdoptLegacyDataDir(resolvedDataDir string) (bool, error) {
	legacy, pending, err := adoptionTrigger(resolvedDataDir)
	if err != nil || !pending {
		return false, err
	}
	entries, err := os.ReadDir(legacy)
	if err != nil {
		return false, fmt.Errorf("adopt legacy data dir: read %s: %w", legacy, err)
	}
	if err := os.MkdirAll(resolvedDataDir, 0o755); err != nil {
		return false, fmt.Errorf("adopt legacy data dir: create %s: %w", resolvedDataDir, err)
	}
	// Vault-key pair preflight (PH-T1 review): .secret_key and sentia.db are
	// a coupled pair, so when BOTH sides hold a key the stale target key is
	// replaced (backed up) rather than skipped — otherwise the moved DB's
	// encrypted columns would be undecryptable forever. An occupied backup
	// name cannot be resolved safely: hard-error BEFORE anything moves and
	// tell the operator to resolve it manually.
	var keyEntry os.DirEntry
	for _, e := range entries {
		if e.Name() == secretKeyFile {
			keyEntry = e
		}
	}
	targetKey := filepath.Join(resolvedDataDir, secretKeyFile)
	replaceTargetKey := false
	if keyEntry != nil {
		if _, err := os.Lstat(targetKey); err == nil {
			replaceTargetKey = true
			backup := filepath.Join(resolvedDataDir, secretKeyBackupFile)
			if _, err := os.Lstat(backup); err == nil {
				return false, fmt.Errorf(
					"adopt legacy data dir: target already holds both %s and %s (a prior adoption may have interrupted) — "+
						"resolve manually (move the backup aside or remove it) and restart",
					secretKeyFile, secretKeyBackupFile)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return false, fmt.Errorf("adopt legacy data dir: stat %s: %w", backup, err)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("adopt legacy data dir: stat %s: %w", targetKey, err)
		}
	}
	// sentia.db moves last: it is the sentinel this very function probes, so
	// until it lands a failed adoption stays retryable on the next boot. The
	// vault key is deferred with it — the pair lands together.
	var dbEntry os.DirEntry
	for _, e := range entries {
		if e.Name() == sentiaDBFile {
			dbEntry = e
			continue
		}
		if e.Name() == secretKeyFile {
			continue
		}
		if err := moveLegacyEntry(legacy, resolvedDataDir, e); err != nil {
			return false, err
		}
	}
	// Land the pair: swap the stale key aside, move the legacy key, then the
	// sentinel. Every interruption point here stays retryable: if the key
	// landed but the DB did not, the next boot finds no target sentia.db and
	// no target-side key collision (the legacy key already owns the name).
	if keyEntry != nil {
		if replaceTargetKey {
			if err := os.Rename(targetKey, filepath.Join(resolvedDataDir, secretKeyBackupFile)); err != nil {
				return false, fmt.Errorf("adopt legacy data dir: back up the stale target %s: %w", secretKeyFile, err)
			}
		}
		if err := moveLegacyEntry(legacy, resolvedDataDir, keyEntry); err != nil {
			return false, err
		}
	}
	if dbEntry != nil {
		if err := moveLegacyEntry(legacy, resolvedDataDir, dbEntry); err != nil {
			return false, err
		}
	}
	logx.Component(logx.ComponentMigration).Info(fmt.Sprintf("adopted legacy data directory ./data -> %s", resolvedDataDir))
	return true, nil
}

// LegacyAdoptionPending reports whether the startup adoption trigger (the
// triple condition in the package comment) holds for resolvedDataDir — the
// exact conditions MaybeAdoptLegacyDataDir probes, evaluated WITHOUT moving
// anything. The sentia demo entry's fail-fast guard (final review I1) uses it:
// seeding a fresh default-root instance while a legacy ./data sits unadopted
// would create the target's sentia.db and permanently defeat adoption
// condition 2, so demo must refuse and point the operator at serve first.
func LegacyAdoptionPending(resolvedDataDir string) (bool, error) {
	_, pending, err := adoptionTrigger(resolvedDataDir)
	return pending, err
}

// adoptionTrigger evaluates the triple trigger condition from the package
// comment without moving anything: it returns the legacy ./data directory and
// true exactly when MaybeAdoptLegacyDataDir would run an adoption for
// resolvedDataDir. Extracted as the single source of the trigger so the demo
// guard's probe can never drift from the adoption's own decision; a stat
// error other than not-exists cannot prove absence and surfaces as an error
// instead of a guess.
func adoptionTrigger(resolvedDataDir string) (string, bool, error) {
	// Condition 1: only the default root adopts. The degenerate fallback
	// DefaultDataDir() == "./data" self-disqualifies below (conditions 2 and
	// 3 then probe the same sentia.db path and cannot both hold).
	if resolvedDataDir != DefaultDataDir() {
		return "", false, nil
	}
	// Condition 2: no instance at the target. A stat error other than
	// not-exists cannot prove absence — surface it instead of guessing.
	targetDB := filepath.Join(resolvedDataDir, sentiaDBFile)
	if _, err := os.Stat(targetDB); err == nil {
		return "", false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", false, fmt.Errorf("adopt legacy data dir: stat %s: %w", targetDB, err)
	}
	// Condition 3: a legacy instance sentinel under the process CWD.
	cwd, err := os.Getwd()
	if err != nil {
		return "", false, fmt.Errorf("adopt legacy data dir: %w", err)
	}
	legacy := filepath.Join(cwd, "data")
	legacyDB := filepath.Join(legacy, sentiaDBFile)
	if _, err := os.Stat(legacyDB); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("adopt legacy data dir: stat %s: %w", legacyDB, err)
	}
	return legacy, true, nil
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
