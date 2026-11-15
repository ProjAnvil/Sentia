// settings_datadirlock_test.go: the derived storage.dataDirLocked row exposed by
// GET /api/settings (D7 Task 6) — locked when the startup DataDir was explicitly
// overridden away from DefaultDataDir() (--data / SENTIA_DATA; the General tab
// renders the data-directory card read-only), unlocked otherwise. The flag is
// derived per request and deliberately absent from KnownSettings, so the
// write-side gate (SetSetting rejecting unknown keys) keeps it read-only even
// through a direct PUT. Store uses OpenPlain (no vec0 in the test binary, see
// mcpserver_test.go).
package server

import (
	"encoding/json"
	"testing"

	"sentia/internal/graph"
	"sentia/internal/model"
	"sentia/internal/store"

	"github.com/gofiber/fiber/v2"
)

// dataDirLockApp builds a minimal full-stack app (designTestApp shape) with an
// explicit startup DataDir, so both sides of the lock comparison are pinned by
// the test rather than the runner's environment.
func dataDirLockApp(t *testing.T, dataDir string) (*fiber.App, string) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/datadirlock.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SeedGroupsOnly(); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("datadirlock@test.local", "datadirlock", "pass123", true, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	gr := graph.New(st, "")
	t.Cleanup(func() { gr.Close() })
	s := &Server{St: st, DataDir: dataDir, G: gr}
	return s.Handler(), token
}

// lockRowOf GETs /api/settings and returns the derived row's value plus whether
// the real storage.dataDir KnownSettings row is still served alongside it.
func lockRowOf(t *testing.T, app *fiber.App, token string) (string, bool) {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", "/api/settings", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/settings = %d %s (want 200)", code, raw)
	}
	items := []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		t.Fatalf("settings list %q is not JSON: %v", raw, err)
	}
	value, found := "", false
	dataDirRow := false
	for _, it := range items {
		if it["key"] == "storage.dataDirLocked" {
			found = true
			value, _ = it["value"].(string)
		}
		if it["key"] == "storage.dataDir" {
			dataDirRow = true
		}
	}
	if !found {
		t.Fatalf("settings list carries no storage.dataDirLocked row: %s", raw)
	}
	return value, dataDirRow
}

// TestListSettingsDataDirLocked: an explicitly overridden startup DataDir (any
// --data / SENTIA_DATA value other than DefaultDataDir()) locks the card.
func TestListSettingsDataDirLocked(t *testing.T) {
	app, token := dataDirLockApp(t, t.TempDir())
	value, dataDirRow := lockRowOf(t, app, token)
	if value != "true" {
		t.Fatalf("storage.dataDirLocked = %q (want \"true\": startup DataDir was overridden)", value)
	}
	if !dataDirRow {
		t.Fatal("the real storage.dataDir KnownSettings row disappeared from the list")
	}
}

// TestListSettingsDataDirUnlocked: the default startup root (~/.sentia) leaves
// the card editable.
func TestListSettingsDataDirUnlocked(t *testing.T) {
	app, token := dataDirLockApp(t, DefaultDataDir())
	value, _ := lockRowOf(t, app, token)
	if value != "false" {
		t.Fatalf("storage.dataDirLocked = %q (want \"false\": startup DataDir is the default)", value)
	}
}

// TestPutSettingDataDirLockedRejected: the derived flag is not a KnownSettings
// key, so a direct PUT cannot fake the lock state.
func TestPutSettingDataDirLockedRejected(t *testing.T) {
	app, token := dataDirLockApp(t, DefaultDataDir())
	code, _ := designReq(t, app, token, "PUT", "/api/settings", map[string]any{"key": "storage.dataDirLocked", "value": "true"})
	if code == fiber.StatusOK {
		t.Fatal("PUT storage.dataDirLocked = 200 (want non-200: the flag is derived, not stored)")
	}
	if value, _ := lockRowOf(t, app, token); value != "false" {
		t.Fatalf("storage.dataDirLocked = %q after a rejected PUT (want \"false\")", value)
	}
}
