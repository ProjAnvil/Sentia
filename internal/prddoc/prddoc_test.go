// prddoc_test.go: parser tests (PRD multiformat spec §3) with in-test fixtures — a
// docx assembled as a real zip (document.xml + rels + media), an xlsx written by
// excelize itself, and a minimal hand-built PDF with a correct xref table. Covers the
// zip-bomb guard, the doc/docx guidance error, budget caps on image collection, and
// the txt/md pass-through.
package prddoc

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// tinyPNG is a 1x1 transparent PNG.
var tinyPNG, _ = base64.StdEncoding.DecodeString(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")

// buildDOCX assembles a minimal but standard docx: one heading, one paragraph, a
// two-cell table, and an inline image referenced through document.xml.rels.
func buildDOCX(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	doc := `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<w:body>
<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>登录模块</w:t></w:r></w:p>
<w:p><w:r><w:t>支持手机号验证码登录。</w:t></w:r></w:p>
<w:p><w:r><w:drawing><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData><pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:blipFill><a:blip r:embed="rId7"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></w:drawing></w:r></w:p>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>字段</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>类型</w:t></w:r></w:p></w:tc></w:tr>
<w:tr><w:tc><w:p><w:r><w:t>phone</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>string</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
</w:body></w:document>`
	rels := `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId7" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>
</Relationships>`
	for name, content := range map[string]string{
		"word/document.xml":            doc,
		"word/_rels/document.xml.rels": rels,
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	img, err := zw.Create("word/media/image1.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := img.Write(tinyPNG); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// buildPDF assembles a one-page PDF with one text draw and a byte-exact xref.
func buildPDF(text string) []byte {
	var objs []string
	objs = append(objs, "<< /Type /Catalog /Pages 2 0 R >>")
	objs = append(objs, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	objs = append(objs, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>")
	stream := fmt.Sprintf("BT /F1 24 Tf 72 700 Td (%s) Tj ET", text)
	objs = append(objs, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	objs = append(objs, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return out.Bytes()
}

func TestExtractFileTxtMdPassthrough(t *testing.T) {
	res, err := ExtractFile("a.md", []byte("# 标题\n正文"))
	if err != nil || res.Markdown != "# 标题\n正文" || len(res.Images) != 0 {
		t.Fatalf("md passthrough broken: %+v %v", res, err)
	}
	if _, err := ExtractFile("a.txt", []byte{0xff, 0xfe, 0x00}); err == nil {
		t.Fatal("non-UTF8 txt must error")
	}
}

func TestExtractFileUnsupportedGuidesDocx(t *testing.T) {
	_, err := ExtractFile("old.doc", []byte("x"))
	if err == nil || !strings.Contains(err.Error(), ".docx") {
		t.Fatalf(".doc must error with docx guidance, got %v", err)
	}
	if _, err := ExtractFile("a.exe", []byte("x")); err == nil {
		t.Fatal("unknown ext must error")
	}
}

func TestExtractDOCXStructure(t *testing.T) {
	res, err := ExtractFile("prd.docx", buildDOCX(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# 登录模块", "支持手机号验证码登录。", "[图1: image1.png]", "| 字段 | 类型 |", "| phone | string |"} {
		if !strings.Contains(res.Markdown, want) {
			t.Fatalf("markdown missing %q:\n%s", want, res.Markdown)
		}
	}
	if res.Tables != 1 {
		t.Fatalf("tables = %d, want 1", res.Tables)
	}
	if len(res.Images) != 1 || res.Images[0].MimeType != "image/png" {
		t.Fatalf("image not collected: %+v", res.Images)
	}
}

func TestExtractPDFText(t *testing.T) {
	res, err := ExtractFile("prd.pdf", buildPDF("Hello PRD"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Markdown, "Hello PRD") {
		t.Fatalf("pdf text missing: %q", res.Markdown)
	}
	// No text and no images -> the honest extraction-failure error.
	if _, err := ExtractFile("empty.pdf", []byte("%PDF-1.4 broken")); err == nil {
		t.Fatal("corrupt pdf must error")
	}
}

func TestExtractXLSXSheets(t *testing.T) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	for i, row := range [][]interface{}{{"字段", "类型"}, {"phone", "string"}, {"age", "int"}} {
		if err := f.SetSheetRow(sheet, fmt.Sprintf("A%d", i+1), &row); err != nil {
			t.Fatal(err)
		}
	}
	buf2, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	data := buf2.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	res, err := ExtractFile("fields.xlsx", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## " + sheet, "| 字段 | 类型 |", "| phone | string |"} {
		if !strings.Contains(res.Markdown, want) {
			t.Fatalf("xlsx markdown missing %q:\n%s", want, res.Markdown)
		}
	}
	if res.Tables != 1 {
		t.Fatalf("tables = %d, want 1", res.Tables)
	}
}

func TestValidateZipBombBudget(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "word/big.bin", Method: zip.Deflate})
	if err != nil {
		t.Fatal(err)
	}
	zeros := make([]byte, 1<<20)
	for i := 0; i < MaxZipBytes>>20+1; i++ { // 101MB of compressible zeros
		if _, err := w.Write(zeros); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := extractDOCXWrapped(buf.Bytes()); err == nil || !strings.Contains(err.Error(), "zip") {
		t.Fatalf("zip bomb must be rejected, got %v", err)
	}
}

// extractDOCXWrapped lets the bomb test hit validateZip without a valid document.xml.
func extractDOCXWrapped(data []byte) (ExtractResult, error) { return extractDOCX(data) }

func TestAddImageBudgetCaps(t *testing.T) {
	var res ExtractResult
	seq := 0
	for i := 0; i < MaxImages+3; i++ {
		addImage(&res, &seq, fmt.Sprintf("img%d.png", i), tinyPNG)
	}
	if len(res.Images) != MaxImages {
		t.Fatalf("images = %d, want cap %d", len(res.Images), MaxImages)
	}
	if len(res.Skipped) != 3 {
		t.Fatalf("skipped = %d, want 3", len(res.Skipped))
	}
}
