// Command indexdocs builds the docs KB index for the KB e2e instance. The
// normal boot data creates the docs directory but no .kbvec; acceptance tests
// that need real kbcli evidence call this helper for that one directory.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ProjAnvil/kbcli/engine"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: indexdocs <docs-root>")
		os.Exit(2)
	}
	root, err := filepath.Abs(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	e, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() { _ = e.Close() }()
	kb := engine.KB{ID: "docs", Root: root, IndexPath: filepath.Join(root, ".kbvec")}
	if _, err := e.Index(context.Background(), kb,
		engine.IndexOptions{Profile: engine.ProfileCustom}, nil); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
