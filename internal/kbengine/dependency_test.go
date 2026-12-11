package kbengine

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	// Importing the engine keeps the dependency required through `go mod tidy`
	// at this stage, before the assembly package uses it in production code.
	_ "github.com/ProjAnvil/kbcli/engine"
)

// repoGoModPath resolves the module file from the package directory, so the
// test works regardless of the directory `go test` is invoked from.
func repoGoModPath(t *testing.T) string {
	t.Helper()
	path := filepath.Join("..", "..", "go.mod")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("locate go.mod at %s: %v", path, err)
	}
	return path
}

// moduleRequirements reads the go directive, the versions named in require
// blocks and the number of replace directives with a small line parser.
func moduleRequirements(t *testing.T, path string) (goDirective string, versions map[string]string, replaces int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()

	versions = map[string]string{}
	requireLine := regexp.MustCompile(`^(\S+)\s+(v\S+)(?:\s+//.*)?$`)
	scanner := bufio.NewScanner(f)
	inRequire := false
	for scanner.Scan() {
		trimmed := strings.TrimSpace(scanner.Text())
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}
		if strings.HasPrefix(trimmed, "go ") {
			goDirective = strings.TrimSpace(strings.TrimPrefix(trimmed, "go "))
			continue
		}
		if fields := strings.Fields(trimmed); len(fields) > 0 && fields[0] == "replace" {
			replaces++
			continue
		}
		if trimmed == "require (" {
			inRequire = true
			continue
		}
		if inRequire && trimmed == ")" {
			inRequire = false
			continue
		}
		candidate := ""
		if inRequire {
			candidate = trimmed
		} else if strings.HasPrefix(trimmed, "require ") {
			candidate = strings.TrimSpace(strings.TrimPrefix(trimmed, "require "))
		}
		if m := requireLine.FindStringSubmatch(candidate); m != nil {
			versions[m[1]] = m[2]
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	return goDirective, versions, replaces
}

func TestGoModPinsPublishedEngine(t *testing.T) {
	goDirective, versions, replaces := moduleRequirements(t, repoGoModPath(t))

	if goDirective != "1.27.4" {
		t.Errorf("go directive is %q, want %q", goDirective, "1.27.4")
	}
	const engineModule = "github.com/ProjAnvil/kbcli/engine"
	if got := versions[engineModule]; got != "v0.8.0" {
		t.Errorf("%s is %q, want %q", engineModule, got, "v0.8.0")
	}
	const langchainModule = "github.com/projanvil/langchain-golang"
	// woca/engine v0.4.0 (the default coding executor) requires langchain-golang
	// v0.16.2; keep the host module on that published version.
	if got := versions[langchainModule]; got != "v0.16.2" {
		t.Errorf("%s is %q, want %q", langchainModule, got, "v0.16.2")
	}
	const wocaEngineModule = "github.com/projanvil/woca/engine"
	if got := versions[wocaEngineModule]; got != "v0.4.0" {
		t.Errorf("%s is %q, want %q", wocaEngineModule, got, "v0.4.0")
	}
	if replaces != 0 {
		t.Errorf("go.mod has %d replace directive(s), want 0", replaces)
	}
}
