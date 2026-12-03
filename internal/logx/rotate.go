// rotate.go: the self-implemented rotating file writer behind the logx file
// sink (spec ruling: no lumberjack, zero new deps). One file per local day
// (sentia-YYYYMMDD.log), a size check at every write (a record that would
// push the current file past maxBytes rotates first — a single record is
// never split, so a file may overshoot by one record), a -NNN sibling suffix
// on same-day size rotations, and a purge down to keepFiles newest files on
// every rotation. All state is guarded by one mutex: slog handlers may be
// shared across goroutines.
package logx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// rotatingWriter is the guarded file sink described in the package comment.
// now is the clock seam (tests inject a fixed time to cross midnight without
// sleeping); production uses time.Now.
type rotatingWriter struct {
	dir       string
	prefix    string // "sentia" -> sentia-YYYYMMDD.log / sentia-YYYYMMDD-NNN.log
	ext       string
	maxBytes  int64
	keepFiles int

	mu      sync.Mutex
	f       *os.File
	curDate string // YYYYMMDD of the open file
	curSize int64  // bytes already in the open file

	now func() time.Time
}

func newRotatingWriter(dir string, maxBytes int64, keepFiles int) *rotatingWriter {
	return newRotatingWriterWithPrefix(dir, "sentia", maxBytes, keepFiles)
}

// newRotatingWriterWithPrefix builds a writer for a named prefix. Component
// loggers pass their sanitized component name so each component owns an
// isolated rotation sequence.
func newRotatingWriterWithPrefix(dir, prefix string, maxBytes int64, keepFiles int) *rotatingWriter {
	return &rotatingWriter{
		dir: dir, prefix: prefix, ext: ".log",
		maxBytes: maxBytes, keepFiles: keepFiles,
		now: time.Now,
	}
}

// open creates the log directory and the first file (Setup's setup step; a
// failure disables the file sink rather than the process).
func (w *rotatingWriter) open() error {
	if err := os.MkdirAll(w.dir, 0o755); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rotateLocked(w.now())
}

// Write implements io.Writer: roll to today's file first (day rollover, and
// size rotation when this record would overflow), then append. Errors
// propagate to the slog handler — the caller's log call fails loudly rather
// than vanishing.
func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.ensureLocked(); err != nil {
		return 0, err
	}
	if w.curSize+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(w.now()); err != nil {
			return 0, err
		}
	}
	n, err := w.f.Write(p)
	w.curSize += int64(n)
	return n, err
}

// path returns the file the writer is appending to: the open file's own name
// when it is open, otherwise the file the lazy reopen would roll to (today's
// dated name under the stable dir). ActiveFilePath exposes this for
// diagnostics and tests.
func (w *rotatingWriter) path() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f != nil {
		return w.f.Name()
	}
	return filepath.Join(w.dir, w.prefix+"-"+w.now().Format("20060102")+w.ext)
}

// Close releases the open file (a later Write reopens lazily).
func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

// ensureLocked opens the current file lazily and rolls over when the local
// day changed since the file was opened.
func (w *rotatingWriter) ensureLocked() error {
	now := w.now()
	if w.f != nil && now.Format("20060102") == w.curDate {
		return nil
	}
	return w.rotateLocked(now)
}

// rotateLocked is the single transition point: close the open file, rename
// it aside when the rotation is a same-day size overflow (a day rollover
// leaves the old name in place — it already carries its date), open (or
// append to) today's file, then purge. An existing same-name file (clock
// skew, or the process restarted within the day) is appended to, never
// truncated.
func (w *rotatingWriter) rotateLocked(now time.Time) error {
	date := now.Format("20060102")
	if w.f != nil {
		_ = w.f.Close()
		w.f = nil
		if date == w.curDate && w.curSize > 0 {
			if err := w.renameAsideLocked(); err != nil {
				return err
			}
		}
	}
	f, err := os.OpenFile(filepath.Join(w.dir, w.prefix+"-"+date+w.ext),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	w.f = f
	w.curDate = date
	w.curSize = fi.Size()
	w.purgeLocked()
	return nil
}

// renameAsideLocked moves the current sentia-YYYYMMDD.log to the first free
// sentia-YYYYMMDD-NNN.log sibling (NNN starting at 001, monotonically up).
func (w *rotatingWriter) renameAsideLocked() error {
	base := w.prefix + "-" + w.curDate
	src := filepath.Join(w.dir, base+w.ext)
	for n := 1; ; n++ {
		dst := filepath.Join(w.dir, fmt.Sprintf("%s-%03d%s", base, n, w.ext))
		if _, err := os.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
			return os.Rename(src, dst)
		} else if err != nil {
			return err
		}
	}
}

// purgeLocked drops the oldest files beyond keepFiles. Sorted by name:
// within one date the rotated -NNN siblings sort before the live base file
// ('-' < '.'), and the fixed-width YYYYMMDD makes cross-date lexical order
// chronological — so ascending order is oldest-first. Removal failures are
// ignored: a stuck old file must never block the live log stream; the next
// rotation retries it.
func (w *rotatingWriter) purgeLocked() {
	matches, err := filepath.Glob(filepath.Join(w.dir, w.prefix+"-*"+w.ext))
	if err != nil || len(matches) <= w.keepFiles {
		return
	}
	sort.Strings(matches)
	for _, old := range matches[:len(matches)-w.keepFiles] {
		_ = os.Remove(old)
	}
}
