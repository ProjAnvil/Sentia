// Package logx is the process-wide structured logging entry point (platform
// hardening spec §2, ruling "stdlib log/slog only, zero new deps"): stdlib
// log/slog with a dual sink — JSON records into a day+size rotating file
// under <dataDir>/logs, plus a TEXT mirror on stderr so the boot-console
// behavior survives. The facade keeps the ~80 migrated legacy log.Printf call
// sites mechanical: same conditions, same message text, an explicit level.
package logx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Rotation defaults (spec §2): one file per local day plus a 20MB size cap,
// the 14 newest files kept.
const (
	defaultMaxBytes  = 20 << 20
	defaultKeepFiles = 14
)

// mu guards std and activeFile. L() takes the read side per call; Setup takes
// the write side exactly once per process entry (tests may re-Setup).
var (
	mu               sync.RWMutex
	std              = slog.New(slog.NewTextHandler(stdErr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	activeFile       *rotatingWriter
	activeComponents = map[string]*rotatingWriter{}
	componentFailure = map[string]bool{}
	activeConfig     = config{maxBytes: defaultMaxBytes, keepFiles: defaultKeepFiles}
	activeLevel      = slog.LevelInfo
)

// stdErr is the writer the TEXT mirror attaches to. A variable (not the
// os.Stderr value) so tests can capture the mirror: handlers bind their
// writer at construction time, so swapping os.Stderr after the fact would
// not be observed.
var stdErr io.Writer = os.Stderr

// exit is the os.Exit indirection so the Fatal helpers stay testable.
var exit = os.Exit

// Option tunes Setup. The zero config writes files at Info level.
type Option func(*config)

type config struct {
	debug       bool
	consoleOnly bool
	maxBytes    int64
	keepFiles   int
	dataDir     string
}

// WithDebug opens the Debug level on both sinks (same as
// SENTIA_LOG_LEVEL=debug).
func WithDebug() Option {
	return func(c *config) { c.debug = true }
}

// WithConsoleOnly installs the stderr TEXT mirror without the rotating file
// sink — short-lived CLI runs and tests that want no files under the data
// dir. The default (no options) writes files.
func WithConsoleOnly() Option {
	return func(c *config) { c.consoleOnly = true }
}

// WithRotation tunes the rotating file limits: maxBytes per file and
// keepFiles retained files. Non-positive values keep the defaults. The same
// limits apply to the central log and every component log.
func WithRotation(maxBytes int64, keepFiles int) Option {
	return func(c *config) {
		if maxBytes > 0 {
			c.maxBytes = maxBytes
		}
		if keepFiles > 0 {
			c.keepFiles = keepFiles
		}
	}
}

// envEnablesDebug reports whether SENTIA_LOG_LEVEL opts the process into the
// Debug level. Only "debug" is honored; anything else keeps Info (an unknown
// value must not silently re-configure logging).
func envEnablesDebug() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("SENTIA_LOG_LEVEL")), "debug")
}

// Setup installs the process logger: JSON to the rotating file
// <dataDir>/logs/sentia-YYYYMMDD.log (day rollover + 20MB size rotation,
// 14 newest files kept) and TEXT to stderr, both at the same level (Info,
// or Debug with WithDebug / SENTIA_LOG_LEVEL=debug). Call once at process
// entry with the RESOLVED data dir, before the store opens, so every later
// line lands in the file. L() keeps answering before Setup (stderr default),
// and a second Setup swaps the sinks cleanly (used by tests).
func Setup(dataDir string, opts ...Option) {
	cfg := config{maxBytes: defaultMaxBytes, keepFiles: defaultKeepFiles, dataDir: dataDir}
	for _, o := range opts {
		o(&cfg)
	}
	level := slog.LevelInfo
	if cfg.debug || envEnablesDebug() {
		level = slog.LevelDebug
	}

	var sinks []slog.Handler
	var fileSink *rotatingWriter
	if !cfg.consoleOnly {
		w := newRotatingWriter(filepath.Join(dataDir, "logs"), cfg.maxBytes, cfg.keepFiles)
		if err := w.open(); err != nil {
			// File logging must never kill the process: say so on the console
			// (the only working sink now) and continue console-only.
			slog.New(slog.NewTextHandler(stdErr, nil)).Error(
				"logx: log file sink unavailable, continuing with the stderr mirror only",
				"dir", filepath.Join(dataDir, "logs"), "err", err)
		} else {
			fileSink = w
			sinks = append(sinks, slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
		}
	}
	sinks = append(sinks, slog.NewTextHandler(stdErr, &slog.HandlerOptions{Level: level}))

	l := slog.New(multiHandler{sinks: sinks})
	mu.Lock()
	prevFile := activeFile
	prevComponents := activeComponents
	activeFile = fileSink
	activeComponents = make(map[string]*rotatingWriter)
	componentFailure = make(map[string]bool)
	activeConfig = cfg
	activeLevel = level
	std = l
	mu.Unlock()
	if prevFile != nil {
		_ = prevFile.Close()
	}
	for _, w := range prevComponents {
		_ = w.Close()
	}
	// Route slog.Default() and any residual stdlib log output (third-party
	// packages) into the same sinks — one logging ecosystem process-wide.
	slog.SetDefault(l)
	// Pre-create the managed component files. A component logger used before
	// Setup still resolves these sinks on its first later record.
	if fileSink != nil {
		for _, name := range componentNames {
			componentSink(name)
		}
	}
}

// L returns the process logger. Before Setup it is a stderr TEXT logger at
// Info (the slog default behavior), so early callers are safe.
func L() *slog.Logger {
	mu.RLock()
	defer mu.RUnlock()
	return std
}

// ActiveFilePath returns the path of the file the rotating sink is currently
// writing to, or "" when no file sink is installed (pre-Setup, or
// WithConsoleOnly). The storage-root migration (internal/server) re-homes the
// sink with a second Setup after the cutover — on unix the old root's logs/
// was renamed away, so a writer left pointing there would die silently at the
// next rollover; this accessor is the seam that pins the re-homing.
func ActiveFilePath() string {
	mu.RLock()
	defer mu.RUnlock()
	if activeFile == nil {
		return ""
	}
	return activeFile.path()
}

// Fatal logs at Error with log.Fatal semantics (fmt.Sprint of the operands)
// and exits with status 1 — the replacement for the startup log.Fatal calls,
// preserving the exit code.
func Fatal(v ...any) {
	L().Error(fmt.Sprint(v...))
	exit(1)
}

// Fatalf logs at Error with log.Fatalf semantics and exits with status 1.
func Fatalf(format string, args ...any) {
	L().Error(fmt.Sprintf(format, args...))
	exit(1)
}

// multiHandler fans every record out to all sinks (the dual-write contract:
// JSON to file + TEXT to stderr). Enabled is true when any sink would take
// the record, so a debug line never disappears just because one sink is
// filtered.
type multiHandler struct {
	sinks []slog.Handler
}

func (h multiHandler) Enabled(ctx context.Context, l slog.Level) bool {
	for _, s := range h.sinks {
		if s.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (h multiHandler) Handle(ctx context.Context, r slog.Record) error {
	var errs []error
	for _, s := range h.sinks {
		if !s.Enabled(ctx, r.Level) {
			continue
		}
		// A clone per sink: handlers must not retain the record, but cloning
		// keeps that a handler-side mutation could never leak sideways.
		if err := s.Handle(ctx, r.Clone()); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (h multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	sinks := make([]slog.Handler, len(h.sinks))
	for i, s := range h.sinks {
		sinks[i] = s.WithAttrs(attrs)
	}
	return multiHandler{sinks: sinks}
}

func (h multiHandler) WithGroup(name string) slog.Handler {
	sinks := make([]slog.Handler, len(h.sinks))
	for i, s := range h.sinks {
		sinks[i] = s.WithGroup(name)
	}
	return multiHandler{sinks: sinks}
}
