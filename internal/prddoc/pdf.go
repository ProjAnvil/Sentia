// pdf.go: PDF reader (PRD multiformat spec §3) — text via ledongthuc/pdf (unchanged
// extraction quality, needs a temp file), embedded images via pdfcpu's in-memory
// ExtractImagesRaw. Whitelist png/jpg for transcription; jpx/jbig2/tiff get skip notes.
// Scan PDFs (no text layer, page-sized images) stop being an error: the pages become
// transcription inputs and the product header says so (spec §4 side effect).
package prddoc

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	pdf "github.com/ledongthuc/pdf"
	pdfcpuapi "github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func extractPDF(data []byte) (ExtractResult, error) {
	text, pageCount, pageCapped := pdfText(data)

	var res ExtractResult
	imgs, skipped, placeholders := pdfImages(data)
	res.Images = imgs
	res.Skipped = skipped

	var sb strings.Builder
	switch {
	case text != "" && len(placeholders) > 0:
		sb.WriteString(text)
		sb.WriteString("\n\n### 文内图片\n\n")
		sb.WriteString(strings.Join(placeholders, "\n"))
		sb.WriteString("\n")
	case text != "":
		sb.WriteString(text)
	case len(placeholders) > 0:
		sb.WriteString(fmt.Sprintf("扫描件 PDF:无文字层,共 %d 页,已提取 %d 张页图待转录。\n\n", pageCount, len(imgs)))
		sb.WriteString(strings.Join(placeholders, "\n"))
		sb.WriteString("\n")
	default:
		return ExtractResult{}, fmt.Errorf("no text extracted from PDF (possibly a scan with no extractable images)")
	}
	if pageCapped {
		res.Skipped = append(res.Skipped, fmt.Sprintf("PDF 超过 %d 页,仅解析前 %d 页", MaxPDFPages, MaxPDFPages))
	}
	res.Markdown = strings.TrimSpace(sb.String())
	return res, nil
}

// pdfText is the pre-existing ledongthuc row-ordered extraction plus the page cap.
func pdfText(data []byte) (text string, pageCount int, capped bool) {
	tmp, err := os.CreateTemp("", "sentia-prd-*.pdf")
	if err != nil {
		return "", 0, false
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", 0, false
	}
	tmp.Close()

	f, r, err := pdf.Open(tmp.Name())
	if err != nil {
		return "", 0, false
	}
	defer f.Close()
	var sb strings.Builder
	pages := r.NumPage()
	if pages > MaxPDFPages {
		capped, pages = true, MaxPDFPages
	}
	for i := 1; i <= pages; i++ {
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
	return strings.TrimSpace(sb.String()), r.NumPage(), capped
}

// pdfImages extracts embedded images in page order via pdfcpu; a shared XObject
// referenced by several pages is transcribed once (objNr dedupe). Failures degrade to
// skip notes — image extraction must never fail the upload.
func pdfImages(data []byte) (imgs []ExtractedImage, skipped []string, placeholders []string) {
	perPage, _ := pdfcpuapi.ExtractImagesRaw(context.Background(), bytes.NewReader(data), nil, nil)
	seen := map[int]bool{}
	var seq int
	var res ExtractResult // borrow addImage's budget/skip bookkeeping
	for pageNr, m := range perPage {
		for _, img := range sortedImages(m) {
			if seen[img.ObjNr] {
				continue
			}
			seen[img.ObjNr] = true
			data, err := io.ReadAll(io.LimitReader(img, MaxImageBytes+1))
			if err != nil {
				continue
			}
			name := fmt.Sprintf("第%d页.%s", pageNr+1, img.FileType)
			if !pdfImageSupported(img.FileType) {
				seq++
				skipped = append(skipped, fmt.Sprintf("图%d %s: 不支持的图片编码(%s,仅 png/jpg 进入转录)", seq, name, img.FileType))
				continue
			}
			n := addImage(&res, &seq, name, data)
			placeholders = append(placeholders, fmt.Sprintf("[图%d: %s]", n, name))
		}
	}
	return res.Images, append(skipped, res.Skipped...), placeholders
}

func pdfImageSupported(fileType string) bool {
	return fileType == "png" || fileType == "jpg" || fileType == "jpeg"
}

// sortedImages walks a page's obj→image map in stable obj order (map iteration order
// would shuffle placeholder numbering between runs).
func sortedImages(m map[int]model.Image) []model.Image {
	objs := make([]int, 0, len(m))
	for k := range m {
		objs = append(objs, k)
	}
	for i := 1; i < len(objs); i++ {
		for j := i; j > 0 && objs[j] < objs[j-1]; j-- {
			objs[j], objs[j-1] = objs[j-1], objs[j]
		}
	}
	out := make([]model.Image, 0, len(objs))
	for _, k := range objs {
		out = append(out, m[k])
	}
	return out
}
