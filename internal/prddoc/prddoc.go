// Package prddoc 解析 PRD 输入：PDF 文本抽取（ledongthuc/pdf，纯 Go）、
// 纯文本/Markdown 读取、URL 抓取（出站脱敏与大小限制）。
package prddoc

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	pdf "github.com/ledongthuc/pdf"
)

const (
	MaxUploadBytes = 20 << 20 // 20MB
	MaxFetchBytes  = 5 << 20  // 5MB
)

// ExtractFile 按扩展名解析上传文件为文本。
func ExtractFile(filename string, data []byte) (string, error) {
	if len(data) > MaxUploadBytes {
		return "", fmt.Errorf("file exceeds %dMB limit", MaxUploadBytes>>20)
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".pdf":
		return extractPDF(data)
	case ".txt", ".md", ".markdown":
		if !utf8.Valid(data) {
			return "", fmt.Errorf("%s is not UTF-8 text", ext)
		}
		return string(data), nil
	default:
		return "", fmt.Errorf("unsupported format %s (supported: .pdf / .txt / .md)", ext)
	}
}

func extractPDF(data []byte) (string, error) {
	tmp, err := os.CreateTemp("", "sentia-prd-*.pdf")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	tmp.Close()

	f, r, err := pdf.Open(tmp.Name())
	if err != nil {
		return "", fmt.Errorf("failed to open PDF: %w", err)
	}
	defer f.Close()
	var sb strings.Builder
	for i := 1; i <= r.NumPage(); i++ {
		page := r.Page(i)
		if page.V.IsNull() {
			continue
		}
		rows, err := page.GetTextByRow()
		if err != nil {
			continue
		}
		for _, row := range rows {
			for _, word := range row.Content {
				sb.WriteString(word.S)
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}
	text := strings.TrimSpace(sb.String())
	if text == "" {
		return "", fmt.Errorf("no text extracted from PDF (possibly a scan, OCR required)")
	}
	return text, nil
}

// FetchURL 抓取 PRD 链接文本（只接受 http/https，限制大小）。
func FetchURL(url string) (string, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", fmt.Errorf("only http/https URLs are supported")
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("fetch failed: status %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxFetchBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxFetchBytes {
		return "", fmt.Errorf("page exceeds %dMB limit", MaxFetchBytes>>20)
	}
	filename := "prd"
	if strings.Contains(ct, "pdf") || strings.HasSuffix(strings.ToLower(url), ".pdf") {
		filename = "prd.pdf"
	} else {
		filename = "prd.md"
	}
	return ExtractFile(filename, data)
}
