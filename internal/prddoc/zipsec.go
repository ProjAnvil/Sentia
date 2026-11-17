// zipsec.go: zip-bomb / path-traversal guard shared by the docx (self-built) and xlsx
// (excelize) readers (PRD multiformat spec §3). OOXML files are zips; Go's archive/zip
// enforces no decompression budget, so this validates every entry BEFORE any consumer
// opens the archive: per-entry and cumulative uncompressed sizes against declared
// headers, plus entry-name traversal rejection. A lying header (small declared, big
// actual) is caught by the readers' io.LimitReader discipline on the consumer side.
package prddoc

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strings"
)

// validateZip checks the central directory of an in-memory zip: entry names stay inside
// the archive, declared uncompressed sizes fit the per-entry and cumulative budgets.
func validateZip(data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("not a valid zip/OOXML file: %w", err)
	}
	var total uint64
	for _, f := range zr.File {
		name := f.Name
		if strings.Contains(name, "..") || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
			return fmt.Errorf("zip entry escapes archive: %s", name)
		}
		if f.UncompressedSize64 > MaxZipBytes {
			return fmt.Errorf("zip entry %s decompresses to %dMB (limit %dMB)", name, f.UncompressedSize64>>20, MaxZipBytes>>20)
		}
		total += f.UncompressedSize64
		if total > MaxZipBytes {
			return fmt.Errorf("zip decompressed total exceeds %dMB (zip bomb?)", MaxZipBytes>>20)
		}
	}
	return nil
}

// readZipEntry reads one entry with a hard cap independent of the declared header
// (a forged small UncompressedSize64 must not stream gigabytes through the reader).
func readZipEntry(zr *zip.Reader, name string, capBytes uint64) ([]byte, error) {
	f := func() *zip.File {
		for _, e := range zr.File {
			if e.Name == name {
				return e
			}
		}
		return nil
	}()
	if f == nil {
		return nil, fmt.Errorf("zip entry %s not found", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, int64(capBytes)+1))
}
