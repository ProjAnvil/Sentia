// component.go: named component loggers. A component logger writes every
// record to the central aggregate and the stderr mirror through the current
// process logger, plus a dedicated rotating file under
// <dataDir>/logs/components/<name>/. The handler resolves its sinks on each
// record, so loggers captured before Setup or across a storage-root migration
// always follow the active log root.
package logx

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
)

// Component names used by Sentia's major subsystems. Only these names get a
// file pre-created at Setup; any other sanitized name gets a file on first use.
const (
	ComponentCLI        = "cli"
	ComponentServer     = "server"
	ComponentStore      = "store"
	ComponentWorkflow   = "workflow"
	ComponentAgent      = "agent"
	ComponentChatbot    = "chatbot"
	ComponentPerception = "perception"
	ComponentGraph      = "graph"
	ComponentKB         = "kb"
	ComponentKBEngine   = "kbengine"
	ComponentSCV        = "scv"
	ComponentDocgen     = "docgen"
	ComponentSense      = "sense"
	ComponentMigration  = "migration"
	ComponentErrcode    = "errcode"
	ComponentDemo       = "demo"
)

var componentNames = []string{
	ComponentCLI, ComponentServer, ComponentStore, ComponentWorkflow,
	ComponentAgent, ComponentChatbot, ComponentPerception, ComponentGraph,
	ComponentKB, ComponentKBEngine, ComponentSCV, ComponentDocgen,
	ComponentSense, ComponentMigration, ComponentErrcode, ComponentDemo,
}

// ComponentNames returns a copy of the managed component list. Callers cannot
// mutate the internal registry through the returned slice.
func ComponentNames() []string {
	return append([]string(nil), componentNames...)
}

// Component returns a logger tagged with the named component. The logger is
// usable before Setup (stderr only) and survives later Setup calls.
func Component(name string) *slog.Logger {
	return slog.New(componentHandler{name: sanitizeComponentName(name)})
}

// ComponentFatal logs at Error through the named component and exits with
// status 1. It is the component-aware replacement for Fatal at process entry.
func ComponentFatal(component string, v ...any) {
	Component(component).Error(fmt.Sprint(v...))
	exit(1)
}

// ComponentFatalf logs a formatted Error through the named component and
// exits with status 1.
func ComponentFatalf(component, format string, args ...any) {
	Component(component).Error(fmt.Sprintf(format, args...))
	exit(1)
}

// ActiveComponentFilePath returns the dedicated file path for a component,
// or "" when no file sink is active. Path lookup never creates a file.
func ActiveComponentFilePath(name string) string {
	key := sanitizeComponentName(name)
	mu.RLock()
	w := activeComponents[key]
	mu.RUnlock()
	if w == nil {
		return ""
	}
	return w.path()
}

// componentSink returns the open rotating writer for a component, creating it
// on first use. File logging failures degrade to the central/stderr sinks and
// are cached until the next Setup so one broken directory cannot emit a stderr
// error for every record.
func componentSink(name string) *rotatingWriter {
	key := sanitizeComponentName(name)
	mu.RLock()
	w := activeComponents[key]
	failed := componentFailure[key]
	cfg := activeConfig
	hasFile := activeFile != nil
	mu.RUnlock()
	if w != nil || failed || !hasFile {
		return w
	}

	fresh := newRotatingWriterWithPrefix(
		filepath.Join(cfg.dataDir, "logs", "components", key),
		key, cfg.maxBytes, cfg.keepFiles)
	if err := fresh.open(); err != nil {
		mu.Lock()
		if !componentFailure[key] {
			componentFailure[key] = true
			mu.Unlock()
			// Component logging must never kill the process. Report once on
			// the working stderr sink and continue with the central log.
			slog.New(slog.NewTextHandler(stdErr, nil)).Error(
				"component log file sink unavailable, continuing with the central log",
				"component", key, "err", err)
		} else {
			mu.Unlock()
		}
		return nil
	}

	mu.Lock()
	if !hasActiveFileLocked() || componentFailure[key] {
		mu.Unlock()
		_ = fresh.Close()
		return nil
	}
	if existing := activeComponents[key]; existing != nil {
		mu.Unlock()
		_ = fresh.Close()
		return existing
	}
	activeComponents[key] = fresh
	mu.Unlock()
	return fresh
}

// hasActiveFileLocked reports whether the current Setup installed a file sink.
// The caller must hold mu for reading or writing.
func hasActiveFileLocked() bool {
	return activeFile != nil
}

// sanitizeComponentName maps arbitrary input to a safe directory and file
// prefix. Only lowercase letters, digits, '_' and '-' survive; separators and
// traversal segments cannot escape the components root.
func sanitizeComponentName(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-'
		if !ok {
			r = '-'
		}
		if r == '-' && lastDash {
			continue
		}
		b.WriteRune(r)
		lastDash = r == '-'
	}
	clean := strings.Trim(b.String(), "-")
	if clean == "" {
		return "unknown"
	}
	return clean
}

// componentHandler is a dynamic slog.Handler. It resolves the active process
// logger and component rotating writer on every record. attrs/groups preserve
// slog With/WithGroup ordering: component stays at the record root, while
// later groups nest their own record fields.
type componentHandler struct {
	name string
	ops  []componentOp
}

type componentOp struct {
	group string
	attrs []slog.Attr
}

func (h componentHandler) Enabled(ctx context.Context, level slog.Level) bool {
	mu.RLock()
	base := std
	active := activeLevel
	mu.RUnlock()
	if level < active {
		return false
	}
	return base.Enabled(ctx, level)
}

func (h componentHandler) Handle(ctx context.Context, r slog.Record) error {
	key := sanitizeComponentName(h.name)
	// Warm a lazily created component sink before taking the read lock. The
	// lock is then held for the whole write so a rehome cannot close the file
	// between sink resolution and Handle.
	componentSink(key)

	mu.RLock()
	defer mu.RUnlock()
	var w *rotatingWriter
	if activeFile != nil {
		w = activeComponents[key]
	}
	return h.handlerLocked(std, activeLevel, w).Handle(ctx, r)
}

func (h componentHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	next := componentHandler{name: h.name, ops: cloneComponentOps(h.ops)}
	if len(next.ops) > 0 && next.ops[len(next.ops)-1].group == "" {
		last := &next.ops[len(next.ops)-1]
		last.attrs = append(append([]slog.Attr(nil), last.attrs...), attrs...)
	} else {
		next.ops = append(next.ops, componentOp{attrs: append([]slog.Attr(nil), attrs...)})
	}
	return next
}

func (h componentHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	next := componentHandler{name: h.name, ops: cloneComponentOps(h.ops)}
	next.ops = append(next.ops, componentOp{group: name})
	return next
}

func cloneComponentOps(ops []componentOp) []componentOp {
	cloned := make([]componentOp, len(ops))
	for i, op := range ops {
		cloned[i] = componentOp{group: op.group}
		if len(op.attrs) > 0 {
			cloned[i].attrs = append([]slog.Attr(nil), op.attrs...)
		}
	}
	return cloned
}

// handlerLocked builds the sink set while mu is held for reading. Passing the
// resolved writer avoids a second lock acquisition during Handle, which would
// either deadlock a write-side Setup or race with its writer close.
func (h componentHandler) handlerLocked(base *slog.Logger, level slog.Level, w *rotatingWriter) slog.Handler {
	key := sanitizeComponentName(h.name)
	sinks := []slog.Handler{base.Handler()}
	if w != nil {
		sinks = append(sinks, slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
	}

	var handler slog.Handler = multiHandler{sinks: sinks}
	handler = handler.WithAttrs([]slog.Attr{slog.String("component", key)})
	for _, op := range h.ops {
		if op.group != "" {
			handler = handler.WithGroup(op.group)
		}
		if len(op.attrs) > 0 {
			handler = handler.WithAttrs(op.attrs)
		}
	}
	return handler
}
