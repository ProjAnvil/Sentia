// cli_test.go: Cobra command surface contract. The binary must keep the
// existing foreground commands and add managed daemon commands.
package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRootCommandSurface(t *testing.T) {
	root := newRootCmd()
	want := []string{"serve", "demo", "agent", "worktrees", "start", "stop", "restart", "status", "version"}
	for _, name := range want {
		cmd, _, err := root.Find([]string{name})
		if err != nil || cmd == nil || cmd.Name() != name {
			t.Fatalf("root command %q missing: cmd=%v err=%v", name, cmd, err)
		}
	}
	if root.PersistentFlags().Lookup("data") == nil {
		t.Fatal("root persistent flag --data is missing")
	}
	for _, name := range []string{"start", "restart", "serve"} {
		cmd, _, err := root.Find([]string{name})
		if err != nil || cmd == nil {
			t.Fatalf("find %s: %v", name, err)
		}
		if cmd.Flags().Lookup("addr") == nil {
			t.Fatalf("%s command has no --addr flag", name)
		}
	}
}

func TestVersionCommand(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"version"})
	if err := root.Execute(); err != nil {
		t.Fatalf("version command: %v", err)
	}
	if !strings.Contains(out.String(), "sentia "+version) {
		t.Fatalf("version output = %q, want sentia %s", out.String(), version)
	}
}
