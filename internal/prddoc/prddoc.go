// Package prddoc parses PRD inputs (PRD multiformat upload spec §3): PDF (text via
// ledongthuc/pdf + embedded images via pdfcpu), DOCX (self-built zip+XML), XLSX
// (excelize iterator), plain-text/Markdown, and URL fetching. The package stays LLM-free —
// extracted images are handed to the server-side Transcriber implementation.
package prddoc

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxUploadBytes = 20 << 20 // 20MB
	MaxFetchBytes  = 5 << 20  // 5MB
	MaxPDFPages    = 500
	MaxImages      = 10        // per document, sent to transcription
	MaxImageBytes  = 5 << 20   // per image
	MaxZipBytes    = 100 << 20 // decompressed budget for docx/xlsx (zip-bomb guard)
	MaxSheetRows   = 2000      // xlsx rows per sheet, truncated beyond
)

// ExtractedImage is one image handed to the vision transcription stage (base64 happens
// at the caller; Source-ish metadata rides the placeholder text in Markdown instead).
type ExtractedImage struct {
	Data     []byte
	MimeType string // image/png | image/jpeg
}

// ExtractResult is the product of one source file: markdown body with inline [image N]
// placeholders, extracted (whitelisted, budgeted) images, and human-readable skip notes
// the caller merges into app_flow_prds.degraded.
type ExtractResult struct {
	Markdown string
	Tables   int
	Images   []ExtractedImage
	Skipped  []string
}

// Transcriber turns one extracted image into markdown text (transcription semantics).
// The production implementation lives in the server assembly layer on top of the
// langchain fork's ImageBlock; prddoc only declares the seam to stay unit-testable.
type Transcriber interface {
	Transcribe(img ExtractedImage) (string, error)
}

// ExtractFile parses an uploaded file into the extraction product by extension.
func ExtractFile(filename string, data []byte) (ExtractResult, error) {
	if len(data) > MaxUploadBytes {
		return ExtractResult{}, fmt.Errorf("file exceeds %dMB limit", MaxUploadBytes>>20)
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".pdf":
		return extractPDF(data)
	case ".docx":
		return extractDOCX(data)
	case ".xlsx":
		return extractXLSX(data)
	case ".txt", ".md", ".markdown":
		if !utf8.Valid(data) {
			return ExtractResult{}, fmt.Errorf("%s is not UTF-8 text", ext)
		}
		return ExtractResult{Markdown: string(data)}, nil
	default:
		return ExtractResult{}, fmt.Errorf("unsupported format %s (supported: .pdf / .docx / .xlsx / .txt / .md; legacy .doc: re-save as .docx and upload again)", ext)
	}
}

// FetchURL fetches a PRD link (http/https only, size-limited) and runs it through the
// same pipeline; the extension is decided by URL suffix with a text default.
func FetchURL(url string) (ExtractResult, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return ExtractResult{}, fmt.Errorf("only http/https URLs are supported")
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return ExtractResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return ExtractResult{}, fmt.Errorf("fetch failed: status %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxFetchBytes+1))
	if err != nil {
		return ExtractResult{}, err
	}
	if len(data) > MaxFetchBytes {
		return ExtractResult{}, fmt.Errorf("page exceeds %dMB limit", MaxFetchBytes>>20)
	}
	filename := "prd.md"
	lower := strings.ToLower(url)
	switch {
	case strings.Contains(ct, "pdf") || strings.HasSuffix(lower, ".pdf"):
		filename = "prd.pdf"
	case strings.HasSuffix(lower, ".docx"):
		filename = "prd.docx"
	case strings.HasSuffix(lower, ".xlsx"):
		filename = "prd.xlsx"
	case strings.HasSuffix(lower, ".txt"):
		filename = "prd.txt"
	}
	return ExtractFile(filename, data)
}
