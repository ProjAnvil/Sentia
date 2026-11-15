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
	"strings"
	"testing"

	"sentia/internal/graph"
	"sentia/internal/model"
	"sentia/internal/store"

	"github.com/gofiber/fiber/v2"
)

// dataDirLockApp builds a minimal full-stack app (designTestApp shape) with an
// explicit startup DataDir, so both sides of the lock comparison are pinned by
// the test rather than the runner's environment. The store is returned too: the
// PUT-guard test asserts the stored value directly (and plants a
// migration-written row the way the migration flow itself writes).
func dataDirLockApp(t *testing.T, dataDir string) (*fiber.App, string, *store.Store) {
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
	return s.Handler(), token, st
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
	app, token, _ := dataDirLockApp(t, t.TempDir())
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
	app, token, _ := dataDirLockApp(t, DefaultDataDir())
	value, _ := lockRowOf(t, app, token)
	if value != "false" {
		t.Fatalf("storage.dataDirLocked = %q (want \"false\": startup DataDir is the default)", value)
	}
}

// TestPutSettingDataDirLockedRejected: the derived flag is not a KnownSettings
// key, so a direct PUT cannot fake the lock state.
func TestPutSettingDataDirLockedRejected(t *testing.T) {
	app, token, _ := dataDirLockApp(t, DefaultDataDir())
	code, _ := designReq(t, app, token, "PUT", "/api/settings", map[string]any{"key": "storage.dataDirLocked", "value": "true"})
	if code == fiber.StatusOK {
		t.Fatal("PUT storage.dataDirLocked = 200 (want non-200: the flag is derived, not stored)")
	}
	if value, _ := lockRowOf(t, app, token); value != "false" {
		t.Fatalf("storage.dataDirLocked = %q after a rejected PUT (want \"false\")", value)
	}
}

// TestPutSettingStorageDataDirRejected (final review I2): storage.dataDir is
// migration-flow-only — a direct PUT would repoint the storage root without moving
// any data (the subtrees strand at the old root). Both writing and clearing through
// PUT /api/settings are rejected with a 400 pointing at POST
// /settings/storage/migrate, and the stored value is untouched; a pre-existing
// value survives the rejected write attempt too.
func TestPutSettingStorageDataDirRejected(t *testing.T) {
	app, token, st := dataDirLockApp(t, t.TempDir())

	code, raw := designReq(t, app, token, "PUT", "/api/settings", map[string]any{"key": "storage.dataDir", "value": t.TempDir()})
	if code != fiber.StatusBadRequest {
		t.Fatalf("PUT storage.dataDir = %d %s (want 400)", code, raw)
	}
	if !strings.Contains(raw, "/api/settings/storage/migrate") {
		t.Fatalf("rejection body %q must point at POST /api/settings/storage/migrate", raw)
	}
	if got := st.GetSetting("storage.dataDir"); got != "" {
		t.Fatalf("storage.dataDir = %q after a rejected PUT (want untouched empty)", got)
	}

	// Clearing is equally forbidden: an empty PUT would reset the root to the startup
	// DataDir and strand whatever the migration already moved.
	code, raw = designReq(t, app, token, "PUT", "/api/settings", map[string]any{"key": "storage.dataDir", "value": ""})
	if code != fiber.StatusBadRequest {
		t.Fatalf("PUT storage.dataDir (clear) = %d %s (want 400)", code, raw)
	}

	// A pre-existing (migration-written) value must survive a rejected direct write.
	if err := st.SetSetting("storage.dataDir", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	code, _ = designReq(t, app, token, "PUT", "/api/settings", map[string]any{"key": "storage.dataDir", "value": "/elsewhere"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("PUT storage.dataDir over existing value = %d (want 400)", code)
	}
	if got := st.GetSetting("storage.dataDir"); got == "" || got == "/elsewhere" {
		t.Fatalf("storage.dataDir = %q after a rejected PUT (want the pre-existing migration value)", got)
	}
}
