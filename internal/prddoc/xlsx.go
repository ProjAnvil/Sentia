// xlsx.go: XLSX reader via excelize (PRD multiformat spec §3). RawCellValue everywhere —
// formula evaluation is a known DoS surface in excelize advisories, and PRD sheets want
// values, not recomputed formulas. The Rows() iterator streams row-by-row under the
// MaxSheetRows cap; floating pictures ride the same transcription channel as docx/pdf
// images. The zip-bomb guard runs before excelize opens the file (excelize has no
// global decompression budget of its own).
package prddoc

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

func extractXLSX(data []byte) (ExtractResult, error) {
	if err := validateZip(data); err != nil {
		return ExtractResult{}, err
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{RawCellValue: true})
	if err != nil {
		return ExtractResult{}, fmt.Errorf("failed to open xlsx: %w", err)
	}
	defer f.Close()

	var res ExtractResult
	var sb strings.Builder
	var imgSeq int
	for _, sheet := range f.GetSheetList() {
		rows, err := f.Rows(sheet)
		if err != nil {
			continue
		}
		var tbl [][]string
		for i := 0; rows.Next(); i++ {
			if i >= MaxSheetRows {
				res.Skipped = append(res.Skipped, fmt.Sprintf("%s: 超过 %d 行截断", sheet, MaxSheetRows))
				break
			}
			cols, err := rows.Columns()
			if err != nil {
				break
			}
			for j, c := range cols {
				cols[j] = cellText(c)
			}
			tbl = append(tbl, cols)
		}
		_ = rows.Close()
		if len(tbl) == 0 {
			continue
		}
		res.Tables++
		sb.WriteString("## " + sheet + "\n\n")
		writeMarkdownTable(&sb, tbl)
		// Floating/embedded pictures: cell-anchored, listed after the grid they belong to.
		for _, cell := range pictureCellsSafe(f, sheet) {
			for _, pic := range picturesSafe(f, sheet, cell) {
				name := fmt.Sprintf("%s!%s.%s", sheet, cell, pic.Extension)
				n := addImage(&res, &imgSeq, name, pic.File)
				sb.WriteString(fmt.Sprintf("[图%d: %s]\n", n, name))
			}
		}
		sb.WriteString("\n")
	}
	res.Markdown = strings.TrimSpace(sb.String())
	if res.Markdown == "" {
		return ExtractResult{}, fmt.Errorf("no sheets extracted from xlsx")
	}
	return res, nil
}

// pictureCellsSafe / picturesSafe wrap the two picture APIs so an advisory-class panic
// or error inside excelize can never take the upload request down with it.
func pictureCellsSafe(f *excelize.File, sheet string) []string {
	defer func() { _ = recover() }()
	cells, err := f.GetPictureCells(sheet)
	if err != nil {
		return nil
	}
	return cells
}

func picturesSafe(f *excelize.File, sheet, cell string) []excelize.Picture {
	defer func() { _ = recover() }()
	pics, err := f.GetPictures(sheet, cell)
	if err != nil {
		return nil
	}
	return pics
}
