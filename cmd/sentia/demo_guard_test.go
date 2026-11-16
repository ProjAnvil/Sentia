// demo_guard_test.go: the sentia demo fail-fast guard (final review I1) — on a
// legacy machine (default root holds no sentia.db while ./data/sentia.db sits
// under the CWD) demo must refuse to seed: a fresh default-root instance would
// permanently defeat the serve-time adoption (condition 2: an existing target
// DB means "not empty") and a later serve would boot EMPTY. The guard decision
// is table-tested here; the diagnostic names the remedy (run serve once to
// adopt, then retry demo). Hermetic like adoptlegacy_test.go (internal/server):
// HOME and CWD are swapped to temp dirs — the real ~/.sentia and the repo
// ./data are never touched.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// demoGuardFixture overrides HOME and CWD: server.DefaultDataDir() resolves
// inside the fake home and the legacy ./data resolves under the fake CWD.
func demoGuardFixture(t *testing.T) (resolved, legacy string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := t.TempDir()
	t.Chdir(cwd)
	return filepath.Join(home, ".sentia"), filepath.Join(cwd, "data")
}

// seedLegacyInstance plants the minimal legacy sentinel: ./data/sentia.db.
func seedLegacyInstance(t *testing.T, legacy string) {
	t.Helper()
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "sentia.db"), []byte("legacy-db"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDemoLegacyGuard(t *testing.T) {
	tests := []struct {
		name    string
		setUp   func(t *testing.T) (resolved, legacy, probe string)
		wantErr bool
		frags   []string // fragments the diagnostic must carry (wantErr only)
	}{
		{
			name: "legacy trigger holds: fail fast with the serve-first diagnostic",
			setUp: func(t *testing.T) (string, string, string) {
				resolved, legacy := demoGuardFixture(t)
				seedLegacyInstance(t, legacy)
				return resolved, legacy, resolved
			},
			wantErr: true,
			frags:   []string{"legacy ./data detected", "sentia serve", "retry demo"},
		},
		{
			name: "explicit --data seeds even beside a legacy ./data (no default-root write)",
			setUp: func(t *testing.T) (string, string, string) {
				_, legacy := demoGuardFixture(t)
				seedLegacyInstance(t, legacy)
				return "", legacy, filepath.Join(t.TempDir(), "explicit-demo-root")
			},
		},
		{
			name: "no legacy instance: the guard passes",
			setUp: func(t *testing.T) (string, string, string) {
				resolved, _ := demoGuardFixture(t)
				return resolved, "", resolved
			},
		},
		{
			name: "already-adopted machine (target holds sentia.db): the guard passes",
			setUp: func(t *testing.T) (string, string, string) {
				resolved, legacy := demoGuardFixture(t)
				seedLegacyInstance(t, legacy)
				if err := os.MkdirAll(resolved, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(resolved, "sentia.db"), []byte("adopted-db"), 0o644); err != nil {
					t.Fatal(err)
				}
				return resolved, legacy, resolved
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, legacy, probe := tt.setUp(t)
			err := demoLegacyGuard(probe)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("demoLegacyGuard() error = nil, want the fail-fast diagnostic")
				}
				for _, frag := range tt.frags {
					if !strings.Contains(err.Error(), frag) {
						t.Fatalf("demoLegacyGuard() error = %q, must contain %q", err.Error(), frag)
					}
				}
				// The guard refuses BEFORE anything else runs: no adoption move
				// (the sentinel stays in ./data) and no default-root instance is
				// created — demo never writes a defeating sentia.db.
				if legacy != "" {
					if _, err := os.Stat(filepath.Join(legacy, "sentia.db")); err != nil {
						t.Fatalf("legacy sentinel disturbed by the guard: %v", err)
					}
				}
				if _, err := os.Lstat(filepath.Join(probe, "sentia.db")); !os.IsNotExist(err) {
					t.Fatalf("guard left a sentia.db at the probe root %s: %v", probe, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("demoLegacyGuard() unexpected error: %v", err)
			}
		})
	}
}
