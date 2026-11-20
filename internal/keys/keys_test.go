// keys_test.go: unit tests of the human-key allocator (human-key spec) — format (first key
// 0001, %04d zero-padding, 10000 past the 9999 cap, 0000 never issued), per-prefix isolation,
// concurrent issuance uniqueness, and the GORM create hook (auto-issue, existing-key preservation,
// batch slice destinations).
package keys

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openKeysDB builds a temp DB with the counter table and the create hook installed (same
// shape as store.Open minus the domain migrations). busy_timeout keeps concurrent writers
// from surfacing SQLITE_BUSY as an error during the concurrency test.
func openKeysDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gormlite.Open("file:"+t.TempDir()+"/keys.db?_pragma=busy_timeout(5000)"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := Register(db); err != nil {
		t.Fatal(err)
	}
	return db
}

// TestNextFirstAndSequence: the counter starts at 0 and the first allocation is 0001 (0000 is
// never issued); subsequent allocations increment; the zero padding follows %04d.
func TestNextFirstAndSequence(t *testing.T) {
	db := openKeysDB(t)
	want := []string{"F0001", "F0002", "F0003", "F0004", "F0005", "F0006", "F0007", "F0008", "F0009", "F0010", "F0011"}
	for i, w := range want {
		got, err := Next(db, "F")
		if err != nil {
			t.Fatalf("Next #%d: %v", i, err)
		}
		if got != w {
			t.Fatalf("Next #%d = %q, want %q", i, got, w)
		}
	}
	// Two-char prefix formats identically.
	if err := db.Exec(`INSERT INTO sys_core_key_counters(prefix, next) VALUES('BR', 40)`).Error; err != nil {
		t.Fatal(err)
	}
	got, err := Next(db, "BR")
	if err != nil || got != "BR0041" {
		t.Fatalf("Next BR = %q, %v; want BR0041", got, err)
	}
}

// TestNextPastCap: the four-digit padding is a minimum, not a cap — 9999 rolls into 10000.
func TestNextPastCap(t *testing.T) {
	db := openKeysDB(t)
	if err := db.Exec(`INSERT INTO sys_core_key_counters(prefix, next) VALUES('F', 9999)`).Error; err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"F10000", "F10001", "F10002"} {
		got, err := Next(db, "F")
		if err != nil {
			t.Fatal(err)
		}
		if got != w {
			t.Fatalf("Next = %q, want %q", got, w)
		}
	}
}

// TestNextPrefixIsolation: counters are per prefix — interleaved allocations never interfere.
func TestNextPrefixIsolation(t *testing.T) {
	db := openKeysDB(t)
	for i := 0; i < 5; i++ {
		for _, p := range []string{"F", "P", "SR"} {
			got, err := Next(db, p)
			if err != nil {
				t.Fatal(err)
			}
			if want := fmt.Sprintf("%s%04d", p, i+1); got != want {
				t.Fatalf("Next %s round %d = %q, want %q", p, i, got, want)
			}
		}
	}
}

// TestNextConcurrentUnique: goroutines issuing concurrently (each through a real transaction,
// the production shape) produce no duplicates and exhaust exactly the expected range.
func TestNextConcurrentUnique(t *testing.T) {
	db := openKeysDB(t)
	const workers, perWorker = 8, 25
	var mu sync.Mutex
	seen := make(map[string]bool)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				var k string
				err := db.Transaction(func(tx *gorm.DB) error {
					var err error
					k, err = Next(tx, "F")
					return err
				})
				if err != nil {
					t.Errorf("Next: %v", err)
					return
				}
				mu.Lock()
				if seen[k] {
					t.Errorf("duplicate key issued: %s", k)
				}
				seen[k] = true
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(seen) != workers*perWorker {
		t.Fatalf("distinct keys = %d, want %d", len(seen), workers*perWorker)
	}
	// The counter must sit exactly at the number of issued keys; the next allocation continues
	// the sequence instead of recycling a gap.
	next, err := Next(db, "F")
	if err != nil || next != "F0201" {
		t.Fatalf("Next after concurrency = %q, %v; want F0201", next, err)
	}
}

// TestRegistry: 12 entries, distinct prefixes, tables matching the models' TableName.
func TestRegistry(t *testing.T) {
	got := Registry()
	if len(got) != 12 {
		t.Fatalf("registry size = %d, want 12", len(got))
	}
	prefixes := map[string]bool{}
	for _, e := range got {
		if prefixes[e.Prefix] {
			t.Fatalf("duplicate prefix %s", e.Prefix)
		}
		prefixes[e.Prefix] = true
		if PrefixOf(e.Model) != e.Prefix {
			t.Fatalf("PrefixOf(%T) = %q, want %q", e.Model, PrefixOf(e.Model), e.Prefix)
		}
		tn, ok := e.Model.(interface{ TableName() string })
		if !ok || tn.TableName() != e.Table {
			t.Fatalf("entry %T table = %q (ok=%v), want %q", e.Model, tn.TableName(), ok, e.Table)
		}
	}
}

// TestCreateHookIssuesKeys: creating registered models through GORM fills empty Key fields
// (struct and batch-slice destinations); non-registered models stay untouched.
func TestCreateHookIssuesKeys(t *testing.T) {
	db := openKeysDB(t)
	if err := db.AutoMigrate(&model.Feature{}, &model.Project{}, &model.Template{}); err != nil {
		t.Fatal(err)
	}
	p := &model.Project{Name: "p"}
	if err := db.Create(p).Error; err != nil {
		t.Fatal(err)
	}
	if p.Key != "P0001" {
		t.Fatalf("project key = %q, want P0001", p.Key)
	}
	for i, w := range []string{"F0001", "F0002", "F0003"} {
		f := &model.Feature{Title: "f", ProjectID: p.ID}
		if err := db.Create(f).Error; err != nil {
			t.Fatal(err)
		}
		if f.Key != w {
			t.Fatalf("feature #%d key = %q, want %q", i, f.Key, w)
		}
	}
	// Batch slice destination: each element keyed, in order.
	fs := []model.Feature{{Title: "b1"}, {Title: "b2"}}
	if err := db.Create(&fs).Error; err != nil {
		t.Fatal(err)
	}
	if fs[0].Key != "F0004" || fs[1].Key != "F0005" {
		t.Fatalf("batch keys = %q,%q; want F0004,F0005", fs[0].Key, fs[1].Key)
	}
	// Non-registered model: hook no-ops.
	tpl := &model.Template{Name: "t", Kind: "spec", Content: "c"}
	if err := db.Create(tpl).Error; err != nil {
		t.Fatal(err)
	}
	if tpl.Name != "t" {
		t.Fatal("template not created")
	}
}

// TestCreateHookPreservesExistingKey: a caller-supplied key is never overwritten, and the
// counter does not advance for it (auto-issue continues from its own sequence).
func TestCreateHookPreservesExistingKey(t *testing.T) {
	db := openKeysDB(t)
	if err := db.AutoMigrate(&model.Feature{}); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{Title: "manual", Key: "F9001"}
	if err := db.Create(f).Error; err != nil {
		t.Fatal(err)
	}
	if f.Key != "F9001" {
		t.Fatalf("manual key overwritten: %q", f.Key)
	}
	auto := &model.Feature{Title: "auto"}
	if err := db.Create(auto).Error; err != nil {
		t.Fatal(err)
	}
	if auto.Key != "F0001" {
		t.Fatalf("auto key = %q, want F0001", auto.Key)
	}
}

// TestKeyJSONExposed: the model json tag surfaces the key in API payloads without handler work.
func TestKeyJSONExposed(t *testing.T) {
	b, err := json.Marshal(&model.Feature{Key: "F0042"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"key":"F0042"`) {
		t.Fatalf("feature JSON missing key: %s", b)
	}
}

// TestNextArgumentGuards: nil tx and empty prefix are coded errors, never panics or silent
// zero-value keys.
func TestNextArgumentGuards(t *testing.T) {
	if _, err := Next(nil, "F"); err == nil {
		t.Fatal("nil tx accepted")
	}
	db := openKeysDB(t)
	if _, err := Next(db, ""); err == nil {
		t.Fatal("empty prefix accepted")
	}
}

// TestTransactionRollbackReturnsNumber: a create that rolls back also rolls its counter
// increment back (both live in the same transaction) — the next successful create reuses
// the number, no phantom advance and no duplicate risk.
func TestTransactionRollbackReturnsNumber(t *testing.T) {
	db := openKeysDB(t)
	if err := db.AutoMigrate(&model.Feature{}); err != nil {
		t.Fatal(err)
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		f := &model.Feature{Title: "doomed"}
		if err := tx.Create(f).Error; err != nil {
			return err
		}
		if f.Key != "F0001" {
			t.Fatalf("in-tx key = %q, want F0001", f.Key)
		}
		return fmt.Errorf("force rollback") // simulates a later failure in the same tx
	})
	if err == nil {
		t.Fatal("transaction unexpectedly committed")
	}
	var n int64
	if err := db.Model(&model.Feature{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("rolled-back row persisted: n=%d err=%v", n, err)
	}
	f := &model.Feature{Title: "after"}
	if err := db.Create(f).Error; err != nil {
		t.Fatal(err)
	}
	if f.Key != "F0001" {
		t.Fatalf("post-rollback key = %q, want F0001 (counter must rewind with the tx)", f.Key)
	}
}

// TestHookFailureFailsCreate: if the allocator breaks (counter table gone), the create FAILS
// with the keys error — a row must never silently land with an empty key through the GORM path.
func TestHookFailureFailsCreate(t *testing.T) {
	db := openKeysDB(t)
	if err := db.AutoMigrate(&model.Feature{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`DROP TABLE sys_core_key_counters`).Error; err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{Title: "no-counter"}
	if err := db.Create(f).Error; err == nil {
		t.Fatal("create succeeded with a broken allocator")
	} else if !strings.Contains(err.Error(), "keys:") {
		t.Fatalf("create error is not the allocator's: %v", err)
	}
	var n int64
	if err := db.Model(&model.Feature{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("row persisted despite allocator failure: n=%d err=%v", n, err)
	}
}

// TestSkipHooksBypassLeavesEmptyAndHookToleratesMapDest: SkipHooks (the sanctioned GORM
// bypass) lands a ” row without the hook firing — the partial-index + backfill design
// tolerates it; and a map destination (no struct Key field) must not panic the hook.
func TestSkipHooksBypassLeavesEmptyAndHookToleratesMapDest(t *testing.T) {
	db := openKeysDB(t)
	if err := db.AutoMigrate(&model.Feature{}); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{Title: "bypassed"}
	if err := db.Session(&gorm.Session{SkipHooks: true}).Create(f).Error; err != nil {
		t.Fatal(err)
	}
	if f.Key != "" {
		t.Fatalf("SkipHooks create unexpectedly keyed: %q", f.Key)
	}
	// Map destination: the hook's dest walk must skip (no Key field) rather than panic.
	if err := db.Table("app_flow_features").Create(map[string]any{"title": "maprow", "state": "draft", "project_id": 0}).Error; err != nil {
		t.Fatalf("map-dest create failed: %v", err)
	}
	// The normal path keeps issuing; both bypassed rows stay '' (backfill's job, covered in store tests).
	auto := &model.Feature{Title: "auto"}
	if err := db.Create(auto).Error; err != nil {
		t.Fatal(err)
	}
	if auto.Key != "F0001" {
		t.Fatalf("auto key = %q, want F0001", auto.Key)
	}
}
