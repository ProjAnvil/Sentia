// index_split_test.go: splitChunks' four rule paths (PRD multiformat spec §5) —
// heading sections prefix every chunk, blank-line blocks aggregate under the cap,
// oversized tables split by header-repeating row groups, and headingless dense text
// keeps the legacy hard-split guarantee.
package store

import (
	"strings"
	"testing"
)

func chunkText(t *testing.T, parts ...string) string {
	t.Helper()
	return strings.Join(parts, "\n")
}

func TestSplitChunksSmallPassthrough(t *testing.T) {
	if got := splitChunks("短文本", 600); len(got) != 1 || got[0] != "短文本" {
		t.Fatalf("small text must pass through, got %v", got)
	}
	if got := splitChunks("", 600); got != nil {
		t.Fatalf("empty text must yield nil, got %v", got)
	}
}

func TestSplitChunksHeadingSections(t *testing.T) {
	text := chunkText(t,
		"# 登录",
		strings.Repeat("手机号验证码登录。", 40), // ~440 runes
		"",
		"# 支付",
		strings.Repeat("余额支付流程。", 40),
	)
	chunks := splitChunks(text, 600)
	if len(chunks) != 2 {
		t.Fatalf("two sections -> two chunks, got %d: %v", len(chunks), chunks)
	}
	for i, want := range []string{"# 登录", "# 支付"} {
		if !strings.HasPrefix(chunks[i], want) {
			t.Errorf("chunk %d missing heading prefix %q", i, want)
		}
	}
}

func TestSplitChunksHeadingPrefixOnEveryChunk(t *testing.T) {
	text := chunkText(t,
		"# 大节",
		strings.Repeat("段落甲。", 150), // 750 runes -> spans chunks
		"",
		strings.Repeat("段落乙。", 30),
	)
	chunks := splitChunks(text, 600)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	for i, ch := range chunks {
		if !strings.HasPrefix(ch, "# 大节") {
			t.Errorf("chunk %d lacks heading prefix", i)
		}
	}
}

func TestSplitChunksTableStaysWholeAndSplitsByRows(t *testing.T) {
	small := "| 字段 | 类型 |\n| --- | --- |\n| phone | string |"
	if got := splitChunks(small, 600); len(got) != 1 || !strings.Contains(got[0], "| phone |") {
		t.Fatalf("small table must stay whole, got %v", got)
	}
	var b strings.Builder
	b.WriteString("| 字段 | 说明 |\n| --- | --- |\n")
	for i := 0; i < 120; i++ {
		b.WriteString("| field" + strings.Repeat("九", 8) + strings.Repeat("0", 3) + " | 长说明文字若干字段说明内容 |\n")
	}
	chunks := splitChunks(b.String(), 600)
	if len(chunks) < 2 {
		t.Fatalf("long table must split, got %d chunks", len(chunks))
	}
	for i, ch := range chunks {
		if !strings.Contains(ch, "| 字段 | 说明 |") {
			t.Errorf("row group %d lost the header", i)
		}
	}
}

func TestSplitChunksDenseTextHardSplits(t *testing.T) {
	dense := strings.Repeat("无标题无空行的密集正文。", 100) // no headings, no blank lines
	chunks := splitChunks(dense, 600)
	if len(chunks) < 2 {
		t.Fatalf("dense text must hard-split, got %d", len(chunks))
	}
	total := 0
	for _, ch := range chunks {
		if l := runeLen(ch); l > 600 {
			t.Errorf("chunk exceeds cap: %d runes", l)
		} else {
			total += l
		}
	}
	if total != runeLen(dense) {
		t.Errorf("hard split lost runes: %d != %d", total, runeLen(dense))
	}
}
