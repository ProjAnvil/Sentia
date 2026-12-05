package parserconfig

import (
	"reflect"
	"testing"
)

func TestDefaultHasAllFormats(t *testing.T) {
	c := Default()
	for _, f := range []string{"pdf", "docx", "xlsx", "pptx", "txt", "md"} {
		if _, ok := c.Formats[f]; !ok {
			t.Fatalf("default config missing format %q", f)
		}
	}
	if !c.Formats["pdf"].ImageRead {
		t.Fatal("pdf image reading must default on")
	}
	if c.Formats["txt"].ImageRead {
		t.Fatal("plain text has no images to read")
	}
}

func TestValidateRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
	}{
		{"unknown format", Config{Version: 1, Formats: map[string]FormatConfig{"exe": {Engine: "go-builtin"}}}},
		{"unknown engine", Config{Version: 1, Formats: map[string]FormatConfig{"pdf": {Engine: "nope"}}}},
		{"unconfigured vision provider", Config{
			Version: 1,
			Formats: map[string]FormatConfig{"pdf": {Engine: "go-builtin", VisionProviderID: "ghost"}},
		}},
		{"bad version", Config{Version: 2, Formats: map[string]FormatConfig{"pdf": {Engine: "go-builtin"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Validate(tt.cfg, []string{"p-1"}, nil); err == nil {
				t.Fatal("validation should reject the config")
			}
		})
	}
}

func TestNormalizeFillsMissingFormats(t *testing.T) {
	cfg := Config{Version: 1, Formats: map[string]FormatConfig{
		"pdf": {Engine: "py-markitdown", ImageRead: true},
	}}
	cfg = cfg.Normalize()
	for _, f := range []string{"docx", "xlsx", "pptx", "txt", "md"} {
		if _, ok := cfg.Formats[f]; !ok {
			t.Fatalf("normalize missing %s", f)
		}
	}
	if cfg.Formats["pdf"].Engine != "py-markitdown" {
		t.Fatal("normalize overwrote an explicit choice")
	}
	if cfg.VisionModels == nil {
		t.Fatal("normalize must make vision overrides non-nil")
	}
}

func TestValidateRejectsUnknownFallbackEngine(t *testing.T) {
	cfg := Config{Version: 1, Formats: map[string]FormatConfig{}, Fallback: []string{"nope"}}
	if err := Validate(cfg, nil, nil); err == nil {
		t.Fatal("unknown fallback engine must be rejected")
	}
}

func TestValidateAcceptsRegisteredVisionProvider(t *testing.T) {
	cfg := Config{
		Version: 1,
		Formats: map[string]FormatConfig{
			"pdf": {Engine: "go-builtin", ImageRead: true, VisionProviderID: "p-1"},
		},
	}
	if err := Validate(cfg, []string{"p-1"}, nil); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestVisionDetectionAndOverride(t *testing.T) {
	providers := []ProviderCatalogItem{
		{ID: "p-1", Name: "OpenAI", Model: "gpt-4o"},
		{ID: "p-2", Name: "Local", Model: "text-only-model"},
		{ID: "p-3", Name: "Anthropic", Model: "claude-3-5-sonnet"},
	}
	view := ModelView(providers, map[string]bool{"p-2": true, "p-1": false})
	got := map[string]bool{}
	for _, item := range view {
		got[item.ID] = item.Vision
		if item.ID == "p-1" && (item.Name != "OpenAI / gpt-4o" || item.ModelName != "gpt-4o") {
			t.Fatalf("provider label = %+v", item)
		}
	}
	want := map[string]bool{"p-1": false, "p-2": true, "p-3": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("vision map = %v, want %v", got, want)
	}
}

func TestDefaultVisionOverrideWins(t *testing.T) {
	cfg := Default()
	cfg.Formats["pdf"] = FormatConfig{Engine: "py-markitdown", ImageRead: true, VisionProviderID: "p-1"}
	b, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Formats["pdf"], cfg.Formats["pdf"]) {
		t.Fatalf("round trip: %+v vs %+v", back.Formats["pdf"], cfg.Formats["pdf"])
	}
}
