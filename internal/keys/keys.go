// Package keys issues human-readable entity keys (human-key spec): one global counter per
// prefix (table sys_core_key_counters, two columns), key format prefix + %04d, counting from 0 with
// the first allocation being 0001 (0000 is never issued), growing past 9999 as %04d dictates
// (10000, 10001, ... no cap). Counting is per prefix across the whole database (no project
// dimension), so issued keys are unique by construction.
//
// Integration is centralized: Register installs a GORM BeforeCreate hook that issues a key
// for every registered model whose Key field is still empty, in the caller's own transaction
// — handlers and store methods need no change to get keys.
package keys

import (
	"fmt"
	"reflect"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// Prefixes of the 12 key-bearing entities (human-key spec registry). PrefixDesign is the 13th
// allocator: the design registry issues DS keys manually in the store (its model has no Key field),
// so it is NOT part of registry below and the create hook never touches it.
const (
	PrefixProject           = "P"  // projects
	PrefixFeature           = "F"  // features
	PrefixRequirement       = "BR" // requirements
	PrefixSystemRequirement = "SR" // system_requirements
	PrefixTestCase          = "TC" // test_cases
	PrefixSprint            = "SP" // sprints
	PrefixRelease           = "RL" // releases
	PrefixWorkflowRun       = "WR" // app_flow_runs
	PrefixDefect            = "DF" // app_quality_defects
	PrefixRepo              = "RP" // app_material_repos
	PrefixDatabase          = "DB" // app_material_databases
	PrefixPipeline          = "PL" // app_agent_pipelines
	PrefixDesign            = "DS" // app_design_registry (issued manually by the store, not via the create hook)
)

// Entry is one model→prefix registration row. Table is carried alongside so the store
// backfill and index DDL do not need to re-derive the physical table name.
type Entry struct {
	// Model is a zero-value instance of the GORM model struct (its TableName() governs).
	Model any
	// Prefix is the entity's key prefix.
	Prefix string
	// Table is the physical table name (model (X) TableName(), spelled out for the raw-SQL
	// backfill and partial-index DDL below).
	Table string
}

// registry is the ordered prefix registry: 12 entities (human-key spec). Order defines the
// deterministic backfill order; it is irrelevant for live issuance (per-prefix counters).
var registry = []Entry{
	{model.Project{}, PrefixProject, model.TableAppOrgProjects},
	{model.Feature{}, PrefixFeature, model.TableAppFlowFeatures},
	{model.Requirement{}, PrefixRequirement, model.TableAppFlowRequirements},
	{model.SystemRequirement{}, PrefixSystemRequirement, model.TableAppFlowSystemRequirements},
	{model.TestCase{}, PrefixTestCase, model.TableAppQualityTestCases},
	{model.Sprint{}, PrefixSprint, model.TableAppFlowSprints},
	{model.Release{}, PrefixRelease, model.TableAppFlowReleases},
	{model.WorkflowRun{}, PrefixWorkflowRun, model.TableAppFlowRuns},
	{model.Defect{}, PrefixDefect, model.TableAppQualityDefects},
	{model.Repo{}, PrefixRepo, model.TableAppMaterialRepos},
	{model.Database{}, PrefixDatabase, model.TableAppMaterialDatabases},
	{model.AgentPipeline{}, PrefixPipeline, model.TableAppAgentPipelines},
}

// Registry returns the model→prefix registry in stable order (callers must not mutate it).
func Registry() []Entry { return registry }

var prefixByType = func() map[reflect.Type]string {
	m := make(map[reflect.Type]string, len(registry))
	for _, e := range registry {
		m[reflect.TypeOf(e.Model)] = e.Prefix
	}
	return m
}()

// PrefixOf reports the registered prefix for a model value ("" when unregistered).
func PrefixOf(v any) string { return prefixByType[reflect.TypeOf(v)] }

// EnsureTable creates the counter table (idempotent). Deliberately two columns only
// (human-key spec): prefix TEXT PRIMARY KEY, next INTEGER NOT NULL.
func EnsureTable(db *gorm.DB) error {
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS sys_core_key_counters (
	  prefix TEXT PRIMARY KEY,
	  next INTEGER NOT NULL)`).Error; err != nil {
		return fmt.Errorf("sys_core_key_counters: %w", err)
	}
	return nil
}

// Next allocates and returns the next key for prefix, running on tx so it participates in
// the caller's transaction (the create-hook and the backfill both rely on this). Sequence:
// INSERT OR IGNORE initializes next=0, then an in-place UPDATE ... RETURNING fetches the
// post-increment value atomically — SQLite has a single writer, so under the same
// transaction the increment cannot race or duplicate.
//
// The statements run through a Session clone: finisher methods (Exec/Raw) replace
// tx.Statement, and when Next is invoked from the BeforeCreate hook that statement is the
// in-flight create — clobbering it corrupts the create. The clone keeps the transaction's
// connection pool (the writes stay in the caller's transaction) while using its own statement.
func Next(tx *gorm.DB, prefix string) (string, error) {
	if tx == nil {
		return "", fmt.Errorf("keys: nil tx")
	}
	if prefix == "" {
		return "", fmt.Errorf("keys: empty prefix")
	}
	tx = tx.Session(&gorm.Session{NewDB: true})
	if err := tx.Exec(`INSERT OR IGNORE INTO sys_core_key_counters(prefix, next) VALUES(?, 0)`, prefix).Error; err != nil {
		return "", fmt.Errorf("keys: init counter %s: %w", prefix, err)
	}
	var next int64
	if err := tx.Raw(`UPDATE sys_core_key_counters SET next = next + 1 WHERE prefix = ? RETURNING next`, prefix).
		Scan(&next).Error; err != nil {
		return "", fmt.Errorf("keys: advance counter %s: %w", prefix, err)
	}
	if next <= 0 {
		return "", fmt.Errorf("keys: counter %s missing after init", prefix)
	}
	return fmt.Sprintf("%s%04d", prefix, next), nil
}

// Register ensures the counter table exists and installs the global create hook: every
// registered model created with an empty Key gets one issued in the same transaction.
// Rows that already carry a Key are never overwritten. Models outside the registry and
// non-struct destinations (maps) are skipped. Called once per *gorm.DB right after open
// (store.Open / store.OpenPlain).
func Register(db *gorm.DB) error {
	if err := EnsureTable(db); err != nil {
		return err
	}
	return db.Callback().Create().Before("gorm:create").Register("sentia:keys.assign", assignHook)
}

// assignHook is the BeforeCreate callback: look up the model's prefix, walk the destination
// (struct or slice of structs), and fill every empty Key field.
func assignHook(tx *gorm.DB) {
	if tx.Statement == nil || tx.Statement.Schema == nil || tx.Statement.SkipHooks {
		return
	}
	prefix, ok := prefixByType[tx.Statement.Schema.ModelType]
	if !ok {
		return // not a key-bearing model
	}
	if tx.Statement.Schema.LookUpField("key") == nil {
		return // registered model without a Key column: nothing to fill
	}
	dest := reflect.Indirect(reflect.ValueOf(tx.Statement.Dest))
	switch dest.Kind() {
	case reflect.Struct:
		assignOne(tx, dest, prefix)
	case reflect.Slice, reflect.Array:
		for i := 0; i < dest.Len(); i++ {
			assignOne(tx, dest.Index(i), prefix)
		}
	}
}

// assignOne fills one struct value's empty Key field, issuing through Next on the same tx.
func assignOne(tx *gorm.DB, v reflect.Value, prefix string) {
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return // map destinations and other shapes carry no settable Key
	}
	fv := v.FieldByName("Key")
	if !fv.IsValid() || fv.Kind() != reflect.String {
		return
	}
	if fv.String() != "" {
		return // an existing key is never overwritten
	}
	k, err := Next(tx, prefix)
	if err != nil {
		tx.AddError(fmt.Errorf("keys: assign %s: %w", prefix, err))
		return
	}
	fv.SetString(k)
}
