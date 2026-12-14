// adoptlegacy_test.go: the startup adoption of the legacy ./data into the
// default data dir (platform hardening spec §1). Hermetic by construction:
// HOME is overridden to a temp dir (DefaultDataDir() resolves inside it — the
// real ~/.sentia is never touched) and t.Chdir swaps the process CWD to a
// temp working dir (the repo ./data is never touched; both restore on exit).
// Store-less by design: adoption is a pure filesystem step that runs BEFORE
// any store opens, so the sentia.db sentinel is a plain file, not a SQLite
// database — adoption moves bytes, it never parses them.
package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// adoptFixture overrides HOME and CWD: DefaultDataDir() becomes
// <fakeHome>/.sentia and the legacy ./data resolves under <fakeCwd>. Returns
// the resolved default data dir (the adoption target) and the legacy dir.
func adoptFixture(t *testing.T) (resolved, legacy string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cwd := t.TempDir()
	t.Chdir(cwd)
	return filepath.Join(home, ".sentia"), filepath.Join(cwd, "data")
}

// seedLegacyDataDir plants a legacy instance in legacy: the sentia.db
// sentinel plus the usual cohabitants (vault key, embed cache, repos tree,
// scv reports, graph snapshot).
func seedLegacyDataDir(t *testing.T, legacy string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(legacy, "repos", "1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(legacy, "embedlab-cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(legacy, "scv"), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, body := range map[string]string{
		"sentia.db":               "legacy-db",
		".secret_key":             "legacy-key",
		"materials.vg":            "legacy-vg",
		"embedlab-cache/blob.bin": "blob",
		"repos/1/README.md":       "repo file",
		"scv/report.json":         "report",
	} {
		if err := os.WriteFile(filepath.Join(legacy, filepath.FromSlash(p)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// legacyIntact asserts every seeded entry is still in the legacy dir.
func legacyIntact(t *testing.T, legacy string) {
	t.Helper()
	for _, name := range []string{
		"sentia.db", ".secret_key", "materials.vg",
		filepath.Join("embedlab-cache", "blob.bin"),
		filepath.Join("repos", "1", "README.md"),
		filepath.Join("scv", "report.json"),
	} {
		if _, err := os.Lstat(filepath.Join(legacy, name)); err != nil {
			t.Fatalf("legacy entry %s disturbed by a no-adopt path: %v", name, err)
		}
	}
}

// TestMaybeAdoptLegacyDataDir: the triple condition (resolved ==
// DefaultDataDir(), no sentia.db at the target, ./data/sentia.db present) —
// each counter-case leaves everything untouched; the positive case moves ALL
// of ./data per entry and leaves the legacy dir an empty shell; pre-existing
// target entries coexist (skipped, never clobbered); a failing move returns
// an error (never a silently-empty instance), names the failing entry, keeps
// the sentinel in ./data so the next boot retries, and the retry adopts.
func TestMaybeAdoptLegacyDataDir(t *testing.T) {
	t.Run("no adopt when the data dir is explicitly set", func(t *testing.T) {
		_, legacy := adoptFixture(t)
		seedLegacyDataDir(t, legacy)
		explicit := filepath.Join(t.TempDir(), "explicit-root")
		adopted, err := MaybeAdoptLegacyDataDir(explicit)
		if adopted || err != nil {
			t.Fatalf("explicit --data must never adopt: adopted=%v err=%v", adopted, err)
		}
		legacyIntact(t, legacy)
		if _, err := os.Lstat(explicit); !os.IsNotExist(err) {
			t.Fatalf("explicit root touched by the no-adopt path: %v", err)
		}
	})

	t.Run("no adopt when the target already has sentia.db", func(t *testing.T) {
		resolved, legacy := adoptFixture(t)
		seedLegacyDataDir(t, legacy)
		if err := os.MkdirAll(resolved, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(resolved, "sentia.db"), []byte("existing-db"), 0o644); err != nil {
			t.Fatal(err)
		}
		adopted, err := MaybeAdoptLegacyDataDir(resolved)
		if adopted || err != nil {
			t.Fatalf("a target with its own sentia.db must never adopt: adopted=%v err=%v", adopted, err)
		}
		legacyIntact(t, legacy)
		if b, err := os.ReadFile(filepath.Join(resolved, "sentia.db")); err != nil || string(b) != "existing-db" {
			t.Fatalf("target sentinel disturbed: %q, %v", b, err)
		}
	})

	t.Run("no adopt when ./data lacks sentia.db", func(t *testing.T) {
		resolved, legacy := adoptFixture(t)
		if err := os.MkdirAll(filepath.Join(legacy, "repos"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(legacy, "repos", "note.txt"), []byte("not an instance"), 0o644); err != nil {
			t.Fatal(err)
		}
		adopted, err := MaybeAdoptLegacyDataDir(resolved)
		if adopted || err != nil {
			t.Fatalf("a ./data without the sentinel must not adopt: adopted=%v err=%v", adopted, err)
		}
		if _, err := os.Lstat(filepath.Join(legacy, "repos", "note.txt")); err != nil {
			t.Fatalf("legacy dir disturbed: %v", err)
		}
		if _, err := os.Lstat(resolved); !os.IsNotExist(err) {
			t.Fatalf("target created by a no-adopt path: %v", err)
		}
	})

	t.Run("no adopt when there is no ./data at all", func(t *testing.T) {
		resolved, _ := adoptFixture(t)
		adopted, err := MaybeAdoptLegacyDataDir(resolved)
		if adopted || err != nil {
			t.Fatalf("no ./data must not adopt: adopted=%v err=%v", adopted, err)
		}
		if _, err := os.Lstat(resolved); !os.IsNotExist(err) {
			t.Fatalf("target created by a no-adopt path: %v", err)
		}
	})

	t.Run("adopt moves every entry and leaves the legacy dir an empty shell", func(t *testing.T) {
		resolved, legacy := adoptFixture(t)
		seedLegacyDataDir(t, legacy)
		adopted, err := MaybeAdoptLegacyDataDir(resolved)
		if !adopted || err != nil {
			t.Fatalf("expected adoption, got adopted=%v err=%v", adopted, err)
		}
		for name, want := range map[string]string{
			"sentia.db":    "legacy-db",
			".secret_key":  "legacy-key",
			"materials.vg": "legacy-vg",
			filepath.Join("embedlab-cache", "blob.bin"): "blob",
			filepath.Join("repos", "1", "README.md"):    "repo file",
			filepath.Join("scv", "report.json"):         "report",
		} {
			b, err := os.ReadFile(filepath.Join(resolved, name))
			if err != nil {
				t.Fatalf("entry %s missing at the target: %v", name, err)
			}
			if string(b) != want {
				t.Fatalf("entry %s content = %q, want %q", name, b, want)
			}
		}
		entries, err := os.ReadDir(legacy)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("legacy dir not left an empty shell: %d entries remain", len(entries))
		}
	})

	t.Run("adopt coexists with pre-existing target entries", func(t *testing.T) {
		resolved, legacy := adoptFixture(t)
		if err := os.MkdirAll(filepath.Join(resolved, "logs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(resolved, "logs", "app.log"), []byte("target-log"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(resolved, "keep.txt"), []byte("target-version"), 0o644); err != nil {
			t.Fatal(err)
		}
		seedLegacyDataDir(t, legacy)
		if err := os.WriteFile(filepath.Join(legacy, "keep.txt"), []byte("legacy-version"), 0o644); err != nil {
			t.Fatal(err)
		}
		adopted, err := MaybeAdoptLegacyDataDir(resolved)
		if !adopted || err != nil {
			t.Fatalf("expected adoption, got adopted=%v err=%v", adopted, err)
		}
		// Skipped entries coexist: the target keeps its version...
		if b, err := os.ReadFile(filepath.Join(resolved, "keep.txt")); err != nil || string(b) != "target-version" {
			t.Fatalf("pre-existing target entry clobbered: %q, %v", b, err)
		}
		if b, err := os.ReadFile(filepath.Join(resolved, "logs", "app.log")); err != nil || string(b) != "target-log" {
			t.Fatalf("pre-existing target logs disturbed: %q, %v", b, err)
		}
		// ...and the legacy twin stays put (no clobber, no merge).
		if b, err := os.ReadFile(filepath.Join(legacy, "keep.txt")); err != nil || string(b) != "legacy-version" {
			t.Fatalf("legacy twin of a skipped entry removed: %q, %v", b, err)
		}
		if b, err := os.ReadFile(filepath.Join(resolved, "sentia.db")); err != nil || string(b) != "legacy-db" {
			t.Fatalf("sentinel not adopted: %q, %v", b, err)
		}
	})

	t.Run("stale target vault key is replaced so key and DB land as a pair", func(t *testing.T) {
		resolved, legacy := adoptFixture(t)
		// Partial prior boot: the target holds a vault key but no sentia.db
		// (MkdirAll -> secrets.New wrote the key -> the store open fatal'd
		// before any DB existed). The legacy key and the legacy DB are the
		// coupled pair — the moved DB's encrypted columns are decryptable
		// only under the legacy key.
		if err := os.MkdirAll(resolved, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(resolved, ".secret_key"), []byte("stale-target-key"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(resolved, "keep.txt"), []byte("target-version"), 0o644); err != nil {
			t.Fatal(err)
		}
		seedLegacyDataDir(t, legacy)
		if err := os.WriteFile(filepath.Join(legacy, "keep.txt"), []byte("legacy-version"), 0o644); err != nil {
			t.Fatal(err)
		}
		adopted, err := MaybeAdoptLegacyDataDir(resolved)
		if !adopted || err != nil {
			t.Fatalf("expected adoption, got adopted=%v err=%v", adopted, err)
		}
		// The legacy key owns the target (stale key replaced, not skipped).
		if b, err := os.ReadFile(filepath.Join(resolved, ".secret_key")); err != nil || string(b) != "legacy-key" {
			t.Fatalf("target vault key = %q (%v), want the legacy key bytes", b, err)
		}
		// The stale target key survives as the documented backup.
		if b, err := os.ReadFile(filepath.Join(resolved, ".secret_key.pre-adopt.bak")); err != nil || string(b) != "stale-target-key" {
			t.Fatalf("key backup = %q (%v), want the stale target key bytes", b, err)
		}
		if b, err := os.ReadFile(filepath.Join(resolved, "sentia.db")); err != nil || string(b) != "legacy-db" {
			t.Fatalf("sentinel not adopted: %q, %v", b, err)
		}
		// Other entries keep the coexist-skip semantics.
		if b, err := os.ReadFile(filepath.Join(resolved, "keep.txt")); err != nil || string(b) != "target-version" {
			t.Fatalf("pre-existing target entry clobbered: %q, %v", b, err)
		}
		if b, err := os.ReadFile(filepath.Join(legacy, "keep.txt")); err != nil || string(b) != "legacy-version" {
			t.Fatalf("legacy twin of a skipped entry removed: %q, %v", b, err)
		}
	})

	t.Run("occupied key backup name is a hard error before anything moves", func(t *testing.T) {
		resolved, legacy := adoptFixture(t)
		if err := os.MkdirAll(resolved, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(resolved, ".secret_key"), []byte("stale-target-key"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(resolved, ".secret_key.pre-adopt.bak"), []byte("older-backup"), 0o600); err != nil {
			t.Fatal(err)
		}
		seedLegacyDataDir(t, legacy)
		adopted, err := MaybeAdoptLegacyDataDir(resolved)
		if adopted || err == nil {
			t.Fatalf("an occupied backup name must hard-error, got adopted=%v err=%v", adopted, err)
		}
		if !strings.Contains(err.Error(), ".secret_key.pre-adopt.bak") {
			t.Fatalf("error must name the blocked backup file and ask for manual resolution, got %q", err)
		}
		// Nothing moved: the sentinel and the legacy key stay in ./data, the
		// target key and the existing backup are untouched.
		legacyIntact(t, legacy)
		if _, err := os.Stat(filepath.Join(resolved, "sentia.db")); !os.IsNotExist(err) {
			t.Fatalf("target sentinel must not land on the blocked adoption: %v", err)
		}
		if b, err := os.ReadFile(filepath.Join(resolved, ".secret_key")); err != nil || string(b) != "stale-target-key" {
			t.Fatalf("target key disturbed by the blocked adoption: %q, %v", b, err)
		}
		if b, err := os.ReadFile(filepath.Join(resolved, ".secret_key.pre-adopt.bak")); err != nil || string(b) != "older-backup" {
			t.Fatalf("existing backup disturbed by the blocked adoption: %q, %v", b, err)
		}
	})

	t.Run("read-only target fails fast and the next boot retries", func(t *testing.T) {
		resolved, legacy := adoptFixture(t)
		seedLegacyDataDir(t, legacy)
		if err := os.MkdirAll(resolved, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(resolved, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(resolved, 0o700) })
		adopted, err := MaybeAdoptLegacyDataDir(resolved)
		if adopted || err == nil {
			t.Fatalf("a failing move must return an error, not adopt silently: adopted=%v err=%v", adopted, err)
		}
		// Fail-fast names the failing entry (per-entry move, no rollback: the
		// D7 ruling — moved entries stay moved, the source of the failed one
		// stays intact). The vault key and sentinel are deferred (the pair
		// lands last), so the first attempted entry is embedlab-cache.
		if !strings.Contains(err.Error(), "embedlab-cache") {
			t.Fatalf("error must name the failing entry, got %q", err)
		}
		// The sentinel stayed in ./data: the failed adoption stays retryable
		// on the next boot.
		if _, err := os.Stat(filepath.Join(legacy, "sentia.db")); err != nil {
			t.Fatalf("sentinel moved despite a failed adoption: %v", err)
		}
		if _, err := os.Stat(filepath.Join(resolved, "sentia.db")); !os.IsNotExist(err) {
			t.Fatalf("target sentinel must not land on failure: %v", err)
		}
		// Retry once the condition clears: full adoption.
		if err := os.Chmod(resolved, 0o700); err != nil {
			t.Fatal(err)
		}
		adopted, err = MaybeAdoptLegacyDataDir(resolved)
		if !adopted || err != nil {
			t.Fatalf("retry after fixing the target must adopt: adopted=%v err=%v", adopted, err)
		}
		if b, err := os.ReadFile(filepath.Join(resolved, "sentia.db")); err != nil || string(b) != "legacy-db" {
			t.Fatalf("sentinel not adopted on retry: %q, %v", b, err)
		}
		if entries, err := os.ReadDir(legacy); err != nil || len(entries) != 0 {
			t.Fatalf("legacy dir not empty after the retry: %d entries, %v", len(entries), err)
		}
	})
}

// TestMoveTree covers the exported reusable move directly: the rename fast
// path (with and without the byte callback), the missing-source error and the
// hard "destination occupied" error (the one rename-failure family that must
// not fall back to copying — callers guarantee an absent destination).
func TestMoveTree(t *testing.T) {
	t.Run("fast path moves a file and reports its size", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "a.txt")
		dstDir := t.TempDir()
		if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
		var got int64
		if err := MoveTree(src, filepath.Join(dstDir, "a.txt"), func(n int64) { got += n }); err != nil {
			t.Fatal(err)
		}
		if got != 5 {
			t.Fatalf("byte progress = %d, want 5", got)
		}
		if b, err := os.ReadFile(filepath.Join(dstDir, "a.txt")); err != nil || string(b) != "hello" {
			t.Fatalf("moved file content: %q, %v", b, err)
		}
		if _, err := os.Lstat(src); !os.IsNotExist(err) {
			t.Fatalf("source not removed: %v", err)
		}
	})

	t.Run("fast path moves a tree with a nil callback", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "repos")
		if err := os.MkdirAll(filepath.Join(src, "1"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "1", "f.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(t.TempDir(), "repos")
		if err := MoveTree(src, dst, nil); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(filepath.Join(dst, "1", "f.txt")); err != nil || string(b) != "x" {
			t.Fatalf("moved tree content: %q, %v", b, err)
		}
	})

	t.Run("missing source is an error", func(t *testing.T) {
		if err := MoveTree(filepath.Join(t.TempDir(), "nope"), filepath.Join(t.TempDir(), "dst"), nil); err == nil {
			t.Fatal("moving a missing source must fail")
		}
	})

	t.Run("occupied destination is a hard error", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "repos")
		if err := os.MkdirAll(filepath.Join(src, "1"), 0o755); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(t.TempDir(), "repos")
		if err := os.MkdirAll(filepath.Join(dst, "occupied"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := MoveTree(src, dst, nil); err == nil {
			t.Fatal("moving onto an occupied destination must fail, not clobber via copy")
		}
		if _, err := os.Lstat(filepath.Join(src, "1")); err != nil {
			t.Fatalf("source disturbed by the rejected move: %v", err)
		}
		if _, err := os.Lstat(filepath.Join(dst, "occupied")); err != nil {
			t.Fatalf("occupied destination disturbed: %v", err)
		}
	})
}

// TestLegacyAdoptionPending (final review I1): the demo fail-fast guard's
// decision table — LegacyAdoptionPending reports exactly when the adoption
// trigger holds (the same triple condition MaybeAdoptLegacyDataDir probes)
// and the probe itself never moves or creates anything: sentia demo must fail
// fast on a legacy machine instead of seeding a fresh default-root instance
// that would permanently defeat adoption condition 2.
func TestLegacyAdoptionPending(t *testing.T) {
	tests := []struct {
		name string
		// setUp builds the fixture and returns the resolved default root (the
		// adoption target) and the legacy ./data dir.
		setUp func(t *testing.T) (resolved, legacy string)
		// explicit, when set, is probed instead of the resolved default root
		// (a deliberate --data / SENTIA_DATA override must never trigger).
		explicit string
		want     bool
	}{
		{
			name: "pending: default root empty and legacy ./data/sentia.db present",
			setUp: func(t *testing.T) (string, string) {
				resolved, legacy := adoptFixture(t)
				seedLegacyDataDir(t, legacy)
				return resolved, legacy
			},
			want: true,
		},
		{
			name: "not pending: an explicit --data root never triggers",
			setUp: func(t *testing.T) (string, string) {
				_, legacy := adoptFixture(t)
				seedLegacyDataDir(t, legacy)
				return "", legacy
			},
			explicit: filepath.Join(t.TempDir(), "explicit-root"),
			want:     false,
		},
		{
			name: "not pending: the target already holds sentia.db (already adopted)",
			setUp: func(t *testing.T) (string, string) {
				resolved, legacy := adoptFixture(t)
				seedLegacyDataDir(t, legacy)
				if err := os.MkdirAll(resolved, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(resolved, "sentia.db"), []byte("adopted-db"), 0o644); err != nil {
					t.Fatal(err)
				}
				return resolved, legacy
			},
			want: false,
		},
		{
			name: "not pending: ./data without the sentinel is not a legacy instance",
			setUp: func(t *testing.T) (string, string) {
				resolved, legacy := adoptFixture(t)
				if err := os.MkdirAll(filepath.Join(legacy, "repos"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(legacy, "repos", "note.txt"), []byte("not an instance"), 0o644); err != nil {
					t.Fatal(err)
				}
				return resolved, legacy
			},
			want: false,
		},
		{
			name: "not pending: no ./data at all",
			setUp: func(t *testing.T) (string, string) {
				resolved, legacy := adoptFixture(t)
				return resolved, legacy
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolved, legacy := tt.setUp(t)
			probe := resolved
			if tt.explicit != "" {
				probe = tt.explicit
			}
			got, err := LegacyAdoptionPending(probe)
			if err != nil {
				t.Fatalf("LegacyAdoptionPending() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("LegacyAdoptionPending() = %v, want %v", got, tt.want)
			}
			// The probe moves nothing: whatever setUp seeded in ./data is intact.
			if _, err := os.Stat(filepath.Join(legacy, "sentia.db")); err != nil && tt.want {
				t.Fatalf("legacy sentinel disturbed by the pending probe: %v", err)
			}
			// The probe creates nothing at the default root (checked on the
			// pending arm only — the already-adopted case legitimately holds
			// the sentia.db its fixture planted).
			if tt.want {
				if _, err := os.Lstat(filepath.Join(probe, "sentia.db")); !os.IsNotExist(err) {
					t.Fatalf("probe left a sentia.db at %s: %v", probe, err)
				}
			}
		})
	}
}
