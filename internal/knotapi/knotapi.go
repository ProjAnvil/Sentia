// Package knotapi wires up the embedded Knot API management engine (github.com/ProjAnvil/knot/backend).
package knotapi

import (
	knot "github.com/ProjAnvil/knot/backend"
	knotmodels "github.com/ProjAnvil/knot/models"
	"gorm.io/gorm"
)

// TablePrefix is the Knot table prefix — like the route prefix /api/knot, a host deployment convention.
const TablePrefix = "knot_"

// The table prefix is process-global for knot models (SetTablePrefix contract: set before first DB use).
// Set at package init so that access through this package at any time (including before knot.New)
// resolves to knot_-prefixed tables, avoiding misreads of the host's legacy apis table.
func init() { knotmodels.SetTablePrefix(TablePrefix) }

// New builds the Knot engine over the host DB (internally sets the knot_ prefix and runs table migrations).
// Constraints:
//   - one instance per process: models.SetTablePrefix is process-global; repeated New re-runs migrations;
//   - auth and RBAC belong to the server layer; the engine itself does not authenticate;
//   - the Knot backend is v0 and its host API is unstable; upgrading requires regression-testing this package and the mounting behavior.
func New(db *gorm.DB) (*knot.Knot, error) {
	return knot.New(knot.Config{
		DB:          db,
		APIPrefix:   "/api/knot",
		TablePrefix: TablePrefix,
	})
}
