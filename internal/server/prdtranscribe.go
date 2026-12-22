// prdtranscribe.go: vision transcription stage (PRD multiformat spec §4) — each
// extracted image becomes markdown text through the configured OpenAI-compatible
// model (ImageBlock rides the langchain fork's multimodal content blocks; no local
// OCR exists in pure Go). Runs in a background goroutine after the upload response:
// per-image results append to ParsedMarkdown immediately and ImagesDone advances as a
// restart-safe cursor; a failure degrades to a placeholder note — the upload itself
// never fails. Uploads are low-frequency, so images transcribe serially per document
// instead of fanning out against a user-configured gateway.
package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/parserconfig"
	"sentia/internal/perception"
	"sentia/internal/prddoc"
	"sentia/internal/store"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
)

// prdTranscribePrompt is the transcription ruling: full text of the image, markdown
// reading order, no external knowledge — a faithful transcript, not a description.
const prdTranscribePrompt = "你是文档配图转录器。请转录这张图中出现的全部文字,按阅读顺序输出 markdown:标题用 #,流程/框图用列表,数据表输出 markdown 表格,坐标轴/图例/脚注文字一并保留。只输出图中实际存在的内容,不要解释、不要推测、不要补充图外知识。图中确实没有文字时,用一句话客观描述图示内容。"

// imageReadSkipReason returns the degradation reason when image reading is off
// for a document format, or "" when transcription should run.
func imageReadSkipReason(cfg parserconfig.Config, ext string) string {
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	fc, ok := cfg.Formats[ext]
	if ok && !fc.ImageRead {
		return "图片阅读已关闭"
	}
	return ""
}

// transcribeImage sends one image through the configured vision provider. An
// empty providerID falls back to the document_vision feature binding or global.
// A missing or failing provider degrades to a placeholder note.
func (s *Server) transcribeImage(ctx context.Context, img prddoc.ExtractedImage, providerID string) (string, error) {
	var cm language.ChatModel
	var err error
	if providerID != "" {
		cm, err = perception.NewChatModelForProvider(s.St, providerID)
	} else {
		cm, err = perception.NewChatModelForFeature(s.St, llm.FeatureDocumentVision)
	}
	if err != nil {
		return "", err
	}
	msg := messages.Human("").WithContentBlocks([]messages.ContentBlock{
		messages.ImageBlock{
			Base64:   base64.StdEncoding.EncodeToString(img.Data),
			MimeType: img.MimeType,
		},
		messages.TextBlock{Text: prdTranscribePrompt},
	})
	out, err := cm.Invoke(ctx, []messages.Message{msg})
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(out.Content)
	if text == "" {
		return "", fmt.Errorf("empty transcription response")
	}
	return text, nil
}

// degradedNote is one entry of the JSON array in prd_documents.degraded.
type degradedNote struct {
	Image  int    `json:"image"`
	Reason string `json:"reason"`
}

// startPRDTranscription launches the background stage for a freshly parsed document
// (images already in memory from the upload request).
func (s *Server) startPRDTranscription(doc *model.PRDDocument, images []prddoc.ExtractedImage) {
	s.runPRDTranscription(doc, images)
}

// resumePRDTranscription continues every document whose cursor is behind after a
// restart; the original file is re-parsed to recover the image bytes.
func (s *Server) resumePRDTranscription() {
	var docs []model.PRDDocument
	if err := s.St.DB().Where("status = 'ready' AND images_done < images").Find(&docs).Error; err != nil {
		return
	}
	for i := range docs {
		doc := docs[i]
		s.runPRDTranscription(&doc, nil)
	}
}

// runPRDTranscription drives one document's images from its cursor to completion.
// nil images (restart resume) re-extracts the stored original; a nil-list failure
// degrades the whole remainder in one pass without any vision calls.
func (s *Server) runPRDTranscription(doc *model.PRDDocument, images []prddoc.ExtractedImage) {
	s.goBackground(func() {
		defer func() { _ = recover() }() // transcription must never take the process down
		d := *doc
		if images == nil {
			imgs, err := s.reextractPRDImages(&d)
			if err != nil {
				s.degradeRemaining(&d, "原件重读失败,重启后未续跑")
				return
			}
			images = imgs
		}
		var notes []degradedNote
		if d.Degraded != "" {
			_ = json.Unmarshal([]byte(d.Degraded), &notes)
		}
		cfg, _ := s.loadParserConfig()
		for i := d.ImagesDone; i < d.Images; i++ {
			var text string
			if reason := imageReadSkipReason(cfg, d.Ext); reason != "" {
				notes = append(notes, degradedNote{Image: i + 1, Reason: reason})
			} else if i < len(images) {
				var terr error
				ext := strings.TrimPrefix(strings.ToLower(d.Ext), ".")
				providerID := cfg.Formats[ext].VisionProviderID
				text, terr = s.transcribeImage(context.Background(), images[i], providerID)
				if terr != nil {
					text = ""
					notes = append(notes, degradedNote{Image: i + 1, Reason: "视觉模型不可用或调用失败"})
				}
			} else {
				notes = append(notes, degradedNote{Image: i + 1, Reason: "图片字节数与计数不一致(文件已变更)"})
			}
			if text != "" {
				d.ParsedMarkdown += fmt.Sprintf("\n\n**[图%d 转录]**\n\n%s", i+1, text)
			} else {
				d.ParsedMarkdown += fmt.Sprintf("\n\n[图%d:未转录(视觉模型不可用或调用失败)]", i+1)
			}
			d.ImagesDone = i + 1
			if b, err := json.Marshal(notes); err == nil {
				d.Degraded = string(b)
			}
			d.Chars = len([]rune(d.ParsedMarkdown))
			_ = s.St.UpdatePRDDocument(&d) // per-image small transaction: resume cursor + product land together
		}
		s.reindexPRDDocument(d.ID)
	})
}

// degradeRemaining finishes a document's cursor with placeholders and no vision calls
// (the resume path that cannot even re-read the original).
func (s *Server) degradeRemaining(d *model.PRDDocument, reason string) {
	var notes []degradedNote
	_ = json.Unmarshal([]byte(d.Degraded), &notes)
	for i := d.ImagesDone; i < d.Images; i++ {
		d.ParsedMarkdown += fmt.Sprintf("\n\n[图%d:未转录(%s)]", i+1, reason)
		notes = append(notes, degradedNote{Image: i + 1, Reason: reason})
	}
	d.ImagesDone = d.Images
	if b, err := json.Marshal(notes); err == nil {
		d.Degraded = string(b)
	}
	d.Chars = len([]rune(d.ParsedMarkdown))
	_ = s.St.UpdatePRDDocument(d)
	s.reindexPRDDocument(d.ID)
}

// reextractPRDImages re-runs the parser on the stored original to recover image bytes.
func (s *Server) reextractPRDImages(doc *model.PRDDocument) ([]prddoc.ExtractedImage, error) {
	data, err := s.readPRDOriginal(doc)
	if err != nil {
		return nil, err
	}
	res, err := prddoc.ExtractFile(doc.OriginalName, data)
	if err != nil {
		return nil, err
	}
	return res.Images, nil
}

// reindexPRDDocument refreshes the "prd" vector chunks (upload indexed the first pass;
// this is the after-transcription completion pass).
func (s *Server) reindexPRDDocument(docID int64) {
	doc, err := s.St.GetPRDDocument(docID)
	if err != nil {
		return
	}
	_ = s.St.IndexEntity(store.ChunkSource{
		EntityType: "prd", EntityID: doc.ID,
		Title: "PRD: " + doc.OriginalName,
		Text:  doc.ParsedMarkdown,
	})
}
