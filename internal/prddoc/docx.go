// docx.go: self-built DOCX reader (PRD multiformat spec §1/§3 — ruling: hand-rolled
// zip+XML over any third-party docx lib for license hygiene). DOCX is a zip of OOXML:
// word/document.xml carries body/tables/headings, word/media/* carries images, and
// word/_rels/document.xml.rels maps blip r:embed ids to media targets. One token pass
// emits markdown in reading order and loads each referenced media entry at its blip so
// placeholder numbering matches the transcription inputs. Elements are matched by local
// name only (OOXML namespace prefixes vary by producer). Strict stdlib encoding/xml:
// no external entities, no DTD expansion — no XXE surface.
package prddoc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strings"
)

// imageMIME whitelists what the transcription stage accepts (spec §3: png/jpeg only).
func imageMIME(name string) (string, bool) {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png", true
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	}
	return "", false
}

// addImage registers one media file with its placeholder number: whitelisted mime +
// within the size/count budget it becomes a transcription input; anything else becomes
// a skip note for prd_documents.degraded. Returns the image's placeholder number.
func addImage(res *ExtractResult, seq *int, name string, data []byte) int {
	*seq++
	n := *seq
	base := path.Base(name)
	mime, ok := imageMIME(name)
	switch {
	case !ok:
		res.Skipped = append(res.Skipped, fmt.Sprintf("图%d %s: 不支持的图片格式(仅 png/jpg 进入转录)", n, base))
	case len(data) > MaxImageBytes:
		res.Skipped = append(res.Skipped, fmt.Sprintf("图%d %s: 超过 %dMB 未转录", n, base, MaxImageBytes>>20))
	case len(res.Images) >= MaxImages:
		res.Skipped = append(res.Skipped, fmt.Sprintf("图%d %s: 超过单文档 %d 张上限未转录", n, base, MaxImages))
	default:
		res.Images = append(res.Images, ExtractedImage{Data: data, MimeType: mime})
	}
	return n
}

// extractDOCX parses word/document.xml into markdown: pStyle Heading1..4 -> #..####,
// numbered paragraphs -> "- " list items, w:tbl -> pipe tables (first row header),
// a:blip -> inline "[图N: name]" placeholders in reading order.
func extractDOCX(data []byte) (ExtractResult, error) {
	if err := validateZip(data); err != nil {
		return ExtractResult{}, err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ExtractResult{}, err
	}
	docXML, err := readZipEntry(zr, "word/document.xml", MaxZipBytes)
	if err != nil {
		return ExtractResult{}, fmt.Errorf("word/document.xml missing (not a standard docx?): %w", err)
	}
	rels := map[string]string{}
	if relXML, err := readZipEntry(zr, "word/_rels/document.xml.rels", 1<<20); err == nil {
		for _, r := range parseRels(relXML) {
			rels[r.id] = r.target
		}
	}

	var res ExtractResult
	var imgSeq int
	var sb strings.Builder
	dec := xml.NewDecoder(bytes.NewReader(docXML))
	dec.Strict = true

	// Paragraph state: text runs, style, list membership; a paragraph inside a table
	// cell folds into the cell instead of the body stream.
	var (
		para      strings.Builder
		paraStyle string
		paraNum   bool
		inPara    bool
		inCell    bool
		curCell   strings.Builder
		curRow    []string
		tblRows   [][]string
	)
	flushPara := func() {
		text := strings.TrimSpace(para.String())
		para.Reset()
		if text == "" {
			paraStyle, paraNum = "", false
			return
		}
		switch {
		case headingLevel(paraStyle) > 0:
			sb.WriteString(strings.Repeat("#", headingLevel(paraStyle)) + " " + text + "\n\n")
		case paraNum:
			sb.WriteString("- " + text + "\n")
		case inCell:
			if curCell.Len() > 0 {
				curCell.WriteString(" ")
			}
			curCell.WriteString(text)
		default:
			sb.WriteString(text + "\n\n")
		}
		paraStyle, paraNum = "", false
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ExtractResult{}, fmt.Errorf("document.xml parse: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				inPara, paraNum, paraStyle = true, false, ""
				para.Reset()
			case "pStyle":
				for _, a := range t.Attr {
					if a.Name.Local == "val" {
						paraStyle = a.Value
					}
				}
			case "numPr":
				paraNum = true
			case "t":
				if inPara || inCell {
					var s string
					if err := dec.DecodeElement(&s, &t); err == nil {
						para.WriteString(s)
					}
				}
			case "blip":
				for _, a := range t.Attr {
					if a.Name.Local != "embed" {
						continue
					}
					// Rel targets resolve relative to the part (word/): "media/image1.png"
					// -> "word/media/image1.png"; a leading "/" is package-absolute.
					target := rels[a.Value]
					if strings.HasPrefix(target, "/") {
						target = strings.TrimPrefix(target, "/")
					} else {
						target = path.Join("word", target)
					}
					img, rerr := readZipEntry(zr, target, MaxImageBytes+1)
					if rerr != nil {
						imgSeq++
						para.WriteString(fmt.Sprintf("[图%d: %s(读取失败)]", imgSeq, path.Base(target)))
						res.Skipped = append(res.Skipped, fmt.Sprintf("图%d %s: 读取失败", imgSeq, path.Base(target)))
						continue
					}
					n := addImage(&res, &imgSeq, target, img)
					para.WriteString(fmt.Sprintf("[图%d: %s]", n, path.Base(target)))
				}
			case "tr":
				curRow = nil
			case "tc":
				inCell, curCell = true, strings.Builder{}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				flushPara()
				inPara = false
			case "tc":
				inCell = false
				curRow = append(curRow, cellText(curCell.String()))
			case "tr":
				if curRow != nil {
					tblRows = append(tblRows, curRow)
				}
				curRow = nil
			case "tbl":
				if len(tblRows) > 0 {
					res.Tables++
					writeMarkdownTable(&sb, tblRows)
				}
				tblRows = nil
			}
		}
	}
	flushPara()

	res.Markdown = strings.TrimSpace(sb.String())
	if res.Markdown == "" && len(res.Images) == 0 && len(res.Skipped) == 0 {
		return ExtractResult{}, fmt.Errorf("no text extracted from docx")
	}
	return res, nil
}

type relEntry struct{ id, target string }

// parseRels extracts Id->Target pairs from the document rels part.
func parseRels(relXML []byte) []relEntry {
	var out []relEntry
	dec := xml.NewDecoder(bytes.NewReader(relXML))
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		if t, ok := tok.(xml.StartElement); ok && t.Name.Local == "Relationship" {
			var e relEntry
			for _, a := range t.Attr {
				switch a.Name.Local {
				case "Id":
					e.id = a.Value
				case "Target":
					e.target = a.Value
				}
			}
			out = append(out, e)
		}
	}
}

// headingLevel maps OOXML style ids (Heading1, heading 2, …) to markdown depth (<=4).
func headingLevel(style string) int {
	s := strings.TrimPrefix(strings.ToLower(style), "heading")
	var lvl int
	if _, err := fmt.Sscanf(s, "%d", &lvl); err != nil {
		return 0
	}
	if lvl < 1 {
		return 0
	}
	return min(lvl, 4)
}

// cellText flattens a table cell for a pipe row: whitespace collapsed, pipes escaped.
func cellText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ReplaceAll(s, "|", `\|`)
}

// writeMarkdownTable renders rows as a pipe table with the first row as header.
func writeMarkdownTable(sb *strings.Builder, rows [][]string) {
	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	if width == 0 {
		return
	}
	pad := func(r []string) []string {
		out := make([]string, width)
		copy(out, r)
		return out
	}
	sb.WriteString("| " + strings.Join(pad(rows[0]), " | ") + " |\n")
	sb.WriteString("|" + strings.Repeat(" --- |", width) + "\n")
	for _, r := range rows[1:] {
		sb.WriteString("| " + strings.Join(pad(r), " | ") + " |\n")
	}
	sb.WriteString("\n")
}
