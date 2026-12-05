package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sentia/internal/model"
	"sentia/internal/parserconfig"
	"sentia/internal/prddoc"
	"sentia/internal/secrets"
	"sentia/internal/store"
)

func TestPRDTranscriptionImageReadDisabled(t *testing.T) {
	s, st, _, _ := designTestApp(t)
	cfg := parserconfig.Default()
	cfg.Formats["docx"] = parserconfig.FormatConfig{Engine: "go-builtin", ImageRead: false}
	b, _ := cfg.Marshal()
	if err := st.SetSetting(parserconfig.SettingKey, string(b)); err != nil {
		t.Fatal(err)
	}

	fc, err := s.loadParserConfig()
	if err != nil {
		t.Fatal(err)
	}
	if fc.Formats["docx"].ImageRead {
		t.Fatal("configured image_read=false must be honored")
	}
	if reason := imageReadSkipReason(fc, "docx"); reason == "" {
		t.Fatal("disabled image reading needs a degradation reason")
	}
	if reason := imageReadSkipReason(fc, "pdf"); reason != "" {
		t.Fatal("enabled image reading must not degrade")
	}
}

func TestVisionModelHelpHonorsDetectionOverride(t *testing.T) {
	providers := []parserconfig.ProviderCatalogItem{
		{ID: "p-1", Name: "Local", Model: "text-only"},
		{ID: "p-2", Name: "OpenAI", Model: "gpt-4o"},
	}
	models := parserconfig.ModelView(providers, map[string]bool{"p-1": true})
	var ids []string
	for _, m := range models {
		ids = append(ids, m.ID)
	}
	if strings.Join(ids, ",") != "p-1,p-2" {
		t.Fatalf("provider order = %v", ids)
	}
	if !models[0].Vision || !models[1].Vision {
		t.Fatalf("detection and override must set vision: %+v", models)
	}
}

func transcriptionUpstream(t *testing.T, answer string, calls chan<- string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls <- body.Model
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":%q,`+
			`"choices":[{"index":0,"message":{"role":"assistant","content":%q},"finish_reason":"stop"}],`+
			`"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`, body.Model, answer)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func createTranscriptionProvider(t *testing.T, st *store.Store, id, name, baseURL, providerModel, key string) {
	t.Helper()
	p := model.LLMProvider{ID: id, Name: name, BaseURL: baseURL, Model: providerModel}
	if err := st.CreateLLMProvider(&p, key); err != nil {
		t.Fatal(err)
	}
}

func awaitTranscriptionCall(t *testing.T, calls <-chan string) string {
	t.Helper()
	select {
	case modelName := <-calls:
		return modelName
	case <-time.After(3 * time.Second):
		t.Fatal("transcription provider was not called")
		return ""
	}
}

func TestTranscribeImageUsesConfiguredProviderAndFeatureFallback(t *testing.T) {
	s, st, _, _ := designTestApp(t)
	vault, err := secrets.New(s.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetVault(vault)
	configuredCalls := make(chan string, 4)
	featureCalls := make(chan string, 4)
	configuredURL := transcriptionUpstream(t, "configured-transcript", configuredCalls)
	featureURL := transcriptionUpstream(t, "feature-transcript", featureCalls)
	createTranscriptionProvider(t, st, "p-configured", "configured", configuredURL, "configured-model", "configured-key")
	createTranscriptionProvider(t, st, "p-feature", "feature", featureURL, "feature-model", "feature-key")
	if err := st.SetGlobalLLMProvider("p-feature"); err != nil {
		t.Fatal(err)
	}

	img := prddoc.ExtractedImage{Data: []byte("png"), MimeType: "image/png"}
	text, err := s.transcribeImage(context.Background(), img, "p-configured")
	if err != nil || text != "configured-transcript" {
		t.Fatalf("configured transcribe = %q, %v", text, err)
	}
	if got := awaitTranscriptionCall(t, configuredCalls); got != "configured-model" {
		t.Fatalf("configured model = %q", got)
	}
	if len(featureCalls) != 0 {
		t.Fatal("configured provider must bypass the document_vision feature provider")
	}

	text, err = s.transcribeImage(context.Background(), img, "")
	if err != nil || text != "feature-transcript" {
		t.Fatalf("fallback transcribe = %q, %v", text, err)
	}
	if got := awaitTranscriptionCall(t, featureCalls); got != "feature-model" {
		t.Fatalf("fallback model = %q", got)
	}
}

func TestRunPRDTranscriptionUsesConfiguredVisionProvider(t *testing.T) {
	s, st, _, _ := designTestApp(t)
	vault, err := secrets.New(s.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetVault(vault)
	configuredCalls := make(chan string, 4)
	featureCalls := make(chan string, 4)
	configuredURL := transcriptionUpstream(t, "configured-transcript", configuredCalls)
	featureURL := transcriptionUpstream(t, "feature-transcript", featureCalls)
	createTranscriptionProvider(t, st, "p-configured", "configured", configuredURL, "configured-model", "configured-key")
	createTranscriptionProvider(t, st, "p-feature", "feature", featureURL, "feature-model", "feature-key")
	if err := st.SetGlobalLLMProvider("p-feature"); err != nil {
		t.Fatal(err)
	}
	cfg := parserconfig.Default()
	cfg.Formats["pdf"] = parserconfig.FormatConfig{
		Engine: "go-builtin", ImageRead: true, VisionProviderID: "p-configured",
	}
	raw, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting(parserconfig.SettingKey, string(raw)); err != nil {
		t.Fatal(err)
	}

	doc := &model.PRDDocument{
		OriginalName: "doc.pdf", Ext: "pdf", MimeType: "application/pdf", Source: "upload",
		Status: "ready", SHA256: "transcribe-config-hash", Images: 1,
	}
	if err := st.DB().Create(doc).Error; err != nil {
		t.Fatal(err)
	}
	s.runPRDTranscription(doc, []prddoc.ExtractedImage{{Data: []byte("png"), MimeType: "image/png"}})

	deadline := time.Now().Add(3 * time.Second)
	for {
		stored, err := st.GetPRDDocument(doc.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.ImagesDone == 1 {
			if !strings.Contains(stored.ParsedMarkdown, "configured-transcript") {
				t.Fatalf("parsed markdown = %q", stored.ParsedMarkdown)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("transcription did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := awaitTranscriptionCall(t, configuredCalls); got != "configured-model" {
		t.Fatalf("configured model = %q", got)
	}
	if len(featureCalls) != 0 {
		t.Fatal("configured vision provider must bypass document_vision fallback")
	}
}
