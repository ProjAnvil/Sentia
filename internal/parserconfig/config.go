// Package parserconfig owns the admin-editable document parsing configuration.
// The setting is stored as a JSON blob in sys_core_settings; the server package
// loads it on each parse so settings-page edits take effect without a restart.
package parserconfig

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SettingKey is the platform settings key for this JSON blob.
const SettingKey = "parser.config"

// FormatConfig is one upload format's parser choice. VisionProviderID names a
// registered LLM provider; the selected provider supplies the vision model.
type FormatConfig struct {
	Engine           string `json:"engine"`
	ImageRead        bool   `json:"image_read"`
	VisionProviderID string `json:"vision_provider_id"`
}

// Config is the stored document parsing policy.
type Config struct {
	Version      int                     `json:"version"`
	Formats      map[string]FormatConfig `json:"formats"`
	Fallback     []string                `json:"fallback"`
	VisionModels map[string]bool         `json:"vision_models"`
}

// ProviderCatalogItem is one registered provider's vision-model entry.
type ProviderCatalogItem struct {
	ID    string
	Name  string
	Model string
}

// ModelCapability is one provider's vision state. Vision is true when the model
// name heuristic matches or the admin explicitly checks the provider.
type ModelCapability struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ProviderName   string `json:"provider_name"`
	ModelName      string `json:"model_name"`
	Vision         bool   `json:"vision"`
	VisionDetected bool   `json:"vision_detected"`
	VisionOverride bool   `json:"vision_override"`
}

var knownFormats = map[string]bool{
	"pdf": true, "docx": true, "xlsx": true, "pptx": true, "txt": true, "md": true,
}

var knownEngines = map[string]bool{
	"go-builtin": true, "py-markitdown": true, "py-pdfplumber": true,
	"py-docling": true, "py-pymupdf": true, "py-calamine": true,
	"py-openpyxl": true, "node-mammoth": true,
}

// Default returns the shipped policy: pure-Go parsing, image reading on for
// formats that can carry images, no external vision model until configured.
func Default() Config {
	return Config{
		Version: 1,
		Formats: map[string]FormatConfig{
			"pdf":  {Engine: "go-builtin", ImageRead: true},
			"docx": {Engine: "go-builtin", ImageRead: true},
			"xlsx": {Engine: "go-builtin", ImageRead: true},
			"pptx": {Engine: "go-builtin", ImageRead: true},
			"txt":  {Engine: "go-builtin", ImageRead: false},
			"md":   {Engine: "go-builtin", ImageRead: false},
		},
		Fallback:     []string{"go-builtin"},
		VisionModels: map[string]bool{},
	}
}

// Parse reads a stored JSON blob. Empty blob means "shipped default".
func Parse(raw []byte) (Config, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return Default(), nil
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("invalid parser config JSON: %w", err)
	}
	return c, nil
}

// Marshal serializes the config with stable field order.
func (c Config) Marshal() ([]byte, error) { return json.Marshal(c) }

// Normalize fills missing format rows from defaults without overwriting an
// explicit choice. It also makes maps non-nil so the UI can edit them safely.
func (c Config) Normalize() Config {
	base := Default()
	if c.Version == 0 {
		c.Version = base.Version
	}
	if c.Formats == nil {
		c.Formats = map[string]FormatConfig{}
	}
	for name, fc := range base.Formats {
		if _, ok := c.Formats[name]; !ok {
			c.Formats[name] = fc
		}
	}
	if len(c.Fallback) == 0 {
		c.Fallback = base.Fallback
	}
	if c.VisionModels == nil {
		c.VisionModels = map[string]bool{}
	}
	return c
}

// Validate rejects unknown formats, unknown engines, and vision provider IDs
// that are not registered. overrides is keyed by provider id and is optional.
func Validate(c Config, providerIDs []string, overrides map[string]bool) error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported config version %d", c.Version)
	}
	known := make(map[string]bool, len(providerIDs))
	for _, id := range providerIDs {
		known[id] = true
	}
	for format, fc := range c.Formats {
		if !knownFormats[format] {
			return fmt.Errorf("unknown format %q", format)
		}
		if !knownEngines[fc.Engine] {
			return fmt.Errorf("unknown engine %q for %s", fc.Engine, format)
		}
		if fc.VisionProviderID != "" && !known[fc.VisionProviderID] {
			return fmt.Errorf("vision provider %q is not registered", fc.VisionProviderID)
		}
	}
	for _, engine := range c.Fallback {
		if !knownEngines[engine] {
			return fmt.Errorf("unknown fallback engine %q", engine)
		}
	}
	for id := range overrides {
		if !known[id] {
			return fmt.Errorf("vision override for unregistered provider %q", id)
		}
	}
	return nil
}

// detectVision is a conservative model-name heuristic. The admin can correct
// it with the per-provider checkbox stored in VisionModels.
func detectVision(name string) bool {
	n := strings.ToLower(name)
	for _, marker := range []string{
		"gpt-4o", "gpt-4.1", "gpt-5", "o1", "o3", "o4",
		"claude-3", "claude-4", "gemini", "qwen-vl", "qwen2-vl",
		"llava", "internvl", "pixtral", "vision", "vl-", "-vl",
	} {
		if strings.Contains(n, marker) {
			return true
		}
	}
	return false
}

// ModelView lists registered providers with detected and effective vision flags.
// Explicit overrides are keyed by provider id and win over the name heuristic.
func ModelView(providers []ProviderCatalogItem, overrides map[string]bool) []ModelCapability {
	out := make([]ModelCapability, 0, len(providers))
	seen := make(map[string]bool, len(providers))
	for _, p := range providers {
		if p.ID == "" || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		label := strings.TrimSpace(p.Name + " / " + p.Model)
		detected := detectVision(p.Model)
		cap := ModelCapability{
			ID: p.ID, Name: label, ProviderName: p.Name, ModelName: p.Model,
			Vision: detected, VisionDetected: detected,
		}
		if v, ok := overrides[p.ID]; ok {
			cap.Vision = v
			cap.VisionOverride = true
		}
		out = append(out, cap)
	}
	return out
}
