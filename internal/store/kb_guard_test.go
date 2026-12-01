package store

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"sentia/internal/model"
)

// kbGuardViolation describes one production store function that writes a
// materialized table without registering a knowledge change.
type kbGuardViolation struct {
	file     string
	function string
	table    string
}

// The 13 materialized tables: eleven entity tables plus the two association
// tables that feed feature-level documents. Raw-SQL tables have no GORM model.
var kbGuardMaterialTables = []string{
	model.TableAppFlowFeatures,
	model.TableAppFlowPrds,
	model.TableAppFlowRequirements,
	model.TableAppFlowSystemRequirements,
	model.TableAppFlowSpecs,
	model.TableAppFlowPlans,
	model.TableAppQualityTestCases,
	model.TableAppFlowExplorationReports,
	model.TableAppFlowAcceptanceReports,
	model.TableAppFlowArtifacts,
	model.TableAppFlowReleases,
	model.TableAppFlowRequirementRepos,
	model.TableAppFlowFeatureRepos,
}

var kbGuardModelTables = map[string]string{
	"Feature":           model.TableAppFlowFeatures,
	"PRDDocument":       model.TableAppFlowPrds,
	"Requirement":       model.TableAppFlowRequirements,
	"SystemRequirement": model.TableAppFlowSystemRequirements,
	"TestCase":          model.TableAppQualityTestCases,
	"Release":           model.TableAppFlowReleases,
	"RequirementRepo":   model.TableAppFlowRequirementRepos,
	"FeatureRepo":       model.TableAppFlowFeatureRepos,
}

var kbGuardWriteMethods = map[string]bool{
	"Create": true, "CreateInBatches": true, "Delete": true,
	"Updates": true, "Update": true, "UpdateColumn": true,
	"Save": true, "Exec": true,
}

var kbGuardRegistrationCalls = map[string]bool{
	"inKBTx": true, "recordKBChange": true, "recordKBChangeForResult": true,
}

// kbGuardIsGORMReceiver reports whether a selector receiver is rooted at a
// *gorm.DB handle (s.db, tx, or a chain such as tx.Model(...)).
func kbGuardIsGORMReceiver(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name == "tx" || e.Name == "db"
	case *ast.SelectorExpr:
		return e.Sel.Name == "db" || kbGuardIsGORMReceiver(e.X)
	case *ast.CallExpr:
		return kbGuardIsGORMReceiver(e.Fun)
	case *ast.ParenExpr:
		return kbGuardIsGORMReceiver(e.X)
	}
	return false
}

func kbGuardTablesInFunc(fn *ast.FuncDecl) map[string]bool {
	found := map[string]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind != token.STRING {
				return true
			}
			literal, err := strconv.Unquote(x.Value)
			if err != nil {
				return true
			}
			for _, table := range kbGuardMaterialTables {
				if strings.Contains(literal, table) {
					found[table] = true
				}
			}
		case *ast.CompositeLit:
			sel, ok := x.Type.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "model" {
				return true
			}
			if table, ok := kbGuardModelTables[sel.Sel.Name]; ok {
				found[table] = true
			}
		}
		return true
	})
	return found
}

func kbGuardHasWrite(fn *ast.FuncDecl) bool {
	hasWrite := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !kbGuardWriteMethods[sel.Sel.Name] || !kbGuardIsGORMReceiver(sel.X) {
			return true
		}
		if sel.Sel.Name == "Exec" && len(call.Args) > 0 {
			if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if sql, err := strconv.Unquote(lit.Value); err == nil {
					head := strings.ToUpper(strings.TrimSpace(sql))
					// DDL and reads in migrations are not materialized data writes.
					if strings.HasPrefix(head, "CREATE ") || strings.HasPrefix(head, "ALTER ") ||
						strings.HasPrefix(head, "DROP ") || strings.HasPrefix(head, "SELECT ") {
						return true
					}
				}
			}
		}
		hasWrite = true
		return true
	})
	return hasWrite
}

func kbGuardHasRegistration(fn *ast.FuncDecl) bool {
	registered := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch f := call.Fun.(type) {
		case *ast.Ident:
			if kbGuardRegistrationCalls[f.Name] {
				registered = true
			}
		case *ast.SelectorExpr:
			if kbGuardRegistrationCalls[f.Sel.Name] {
				registered = true
			}
		}
		return true
	})
	return registered
}

// kbGuardExempt keeps schema-maintenance functions and transaction helpers out
// of the guard: migrations/DDL create tables rather than materialized content,
// and a helper taking *gorm.DB always runs inside a caller's inKBTx.
func kbGuardExempt(fn *ast.FuncDecl) bool {
	name := fn.Name.Name
	for _, prefix := range []string{"migrate", "backfill", "ensure"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	if fn.Type.Params != nil {
		for _, field := range fn.Type.Params.List {
			typ := field.Type
			if star, ok := typ.(*ast.StarExpr); ok {
				typ = star.X
			}
			if sel, ok := typ.(*ast.SelectorExpr); ok && sel.Sel.Name == "DB" {
				return true
			}
		}
	}
	return false
}

// kbGuardViolations scans production files in dir. Test fixtures are skipped;
// demo seed files live outside the store package and are exempt by location.
func kbGuardViolations(dir string) ([]kbGuardViolation, error) {
	set := token.NewFileSet()
	pkgs, err := parser.ParseDir(set, dir, func(info os.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, 0)
	if err != nil {
		return nil, err
	}
	var violations []kbGuardViolation
	for _, pkg := range pkgs {
		for name, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil || kbGuardExempt(fn) {
					continue
				}
				if !kbGuardHasWrite(fn) || kbGuardHasRegistration(fn) {
					continue
				}
				for table := range kbGuardTablesInFunc(fn) {
					violations = append(violations, kbGuardViolation{
						file: name, function: fn.Name.Name, table: table,
					})
				}
			}
		}
	}
	return violations, nil
}

func TestKBGuardDetectsUnwrappedWrite(t *testing.T) {
	const name = "zz_kb_guard_violation.go"
	body := `package store

import "sentia/internal/model"

func kbGuardViolationFixture(s *Store) error {
	return s.db.Create(&model.Feature{}).Error
}
`
	if err := os.WriteFile(filepath.Join(".", name), []byte(body), 0o600); err != nil {
		t.Fatalf("write guard fixture: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(name) })

	violations, err := kbGuardViolations(".")
	if err != nil {
		t.Fatalf("scan store package: %v", err)
	}
	found := false
	for _, v := range violations {
		if v.function == "kbGuardViolationFixture" && v.table == "app_flow_features" {
			found = true
		}
	}
	if !found {
		t.Fatalf("guard did not detect the unwrapped fixture write in %v", violations)
	}
}

func TestKBGuardProductionWritesAreRegistered(t *testing.T) {
	violations, err := kbGuardViolations(".")
	if err != nil {
		t.Fatalf("scan store package: %v", err)
	}
	if len(violations) > 0 {
		for _, v := range violations {
			t.Errorf("unregistered write in %s (%s) to %s", v.function, v.file, v.table)
		}
	}
}
