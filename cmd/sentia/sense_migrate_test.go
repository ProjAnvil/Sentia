// sense_migrate_test.go: the one-time migration onto the sense loop's hot settings key
// repo.senseIntervalMinutes (final review C1) — the pre-branch scheduler read the legacy
// repo.sense_interval duration setting (SENTIA_REPO_SENSE_INTERVAL env fallback, 10m
// default), and its retirement must not change any deployment's effective interval.
// Precedence: an existing new-key value (including the literal "0" opt-out) always wins;
// else the legacy setting converted to whole minutes; else the env; else the shipped
// default "10" — the pre-branch deployment was always-on at 10m, so an unconfigured
// instance stays on. Store uses OpenPlain (no vec0 in the test binary, see open_test.go).
package main

import (
	"testing"

	"sentia/internal/store"
)

func migrateSenseStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.OpenPlain(t.TempDir()+"/sense_migrate.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// seedLegacySenseInterval plants a raw legacy repo.sense_interval row: the key predates
// the KnownSettings write guard (it was never a legal PUT /settings key, so a surviving
// row can only have been written against the DB directly — exactly how the test plants it).
func seedLegacySenseInterval(t *testing.T, s *store.Store, val string) {
	t.Helper()
	if err := s.DB().Exec(`INSERT INTO sys_core_settings (key, value, is_secret, updated_at) VALUES ('repo.sense_interval', ?, 0, '2026-11-01 00:00:00')`, val).Error; err != nil {
		t.Fatal(err)
	}
}

func TestMigrateSenseIntervalSettingPrecedence(t *testing.T) {
	tests := []struct {
		name   string
		oldSet string // legacy repo.sense_interval row ("" = absent)
		env    string // SENTIA_REPO_SENSE_INTERVAL ("" = unset)
		newKey string // pre-existing repo.senseIntervalMinutes row ("" = absent)
		want   string // expected repo.senseIntervalMinutes after migration
	}{
		{name: "legacy setting converts to minutes", oldSet: "15m", want: "15"},
		{name: "legacy hours convert", oldSet: "1h", want: "60"},
		{name: "sub-minute legacy rounds up to 1 (0 would disable)", oldSet: "45s", want: "1"},
		{name: "legacy setting wins over env", oldSet: "15m", env: "25m", want: "15"},
		{name: "env used when no legacy setting", env: "25m", want: "25"},
		{name: "neither migrates to the always-on default 10", want: "10"},
		{name: "invalid legacy falls to env", oldSet: "abc", env: "25m", want: "25"},
		{name: "non-positive legacy meant the 10m default and falls through", oldSet: "0", want: "10"},
		{name: "invalid env falls to the default", env: "soon", want: "10"},
		{name: "explicit new key wins over legacy and env", oldSet: "15m", env: "25m", newKey: "5", want: "5"},
		{name: "explicit new key 0 stays 0 (opt-out is deliberate)", oldSet: "15m", env: "25m", newKey: "0", want: "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := migrateSenseStore(t)
			if tt.oldSet != "" {
				seedLegacySenseInterval(t, s, tt.oldSet)
			}
			if tt.env != "" {
				t.Setenv("SENTIA_REPO_SENSE_INTERVAL", tt.env)
			}
			if tt.newKey != "" {
				if err := s.SetSetting("repo.senseIntervalMinutes", tt.newKey); err != nil {
					t.Fatal(err)
				}
			}
			migrateSenseIntervalSetting(s)
			if got := s.GetSetting("repo.senseIntervalMinutes"); got != tt.want {
				t.Fatalf("repo.senseIntervalMinutes after migration = %q, want %q", got, tt.want)
			}
			// Idempotent: a second boot with the same inputs is a no-op (the new key is set now).
			migrateSenseIntervalSetting(s)
			if got := s.GetSetting("repo.senseIntervalMinutes"); got != tt.want {
				t.Fatalf("repo.senseIntervalMinutes after second migration = %q, want stable %q", got, tt.want)
			}
		})
	}
}

// TestMigrateSenseIntervalSettingLeavesLegacyRow: the legacy repo.sense_interval row is
// read but never modified or deleted — the migration copies, it does not move, so a
// downgrade keeps the old configuration intact.
func TestMigrateSenseIntervalSettingLeavesLegacyRow(t *testing.T) {
	s := migrateSenseStore(t)
	seedLegacySenseInterval(t, s, "30m")
	migrateSenseIntervalSetting(s)
	if got := s.GetSetting("repo.sense_interval"); got != "30m" {
		t.Fatalf("repo.sense_interval after migration = %q, want untouched \"30m\"", got)
	}
}
