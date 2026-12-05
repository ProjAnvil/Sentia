// parser_config.go: admin document-parsing settings (2026-12-05 spec §5/§16).
// GET returns the shipped/default policy plus the registered provider catalog
// with vision detection. PUT validates and persists the JSON blob in settings;
// the parser reads it hot on each upload, so no restart is needed.
package server

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/parserconfig"
)

// parserConfigEngines is the engine catalog exposed to the settings page.
// IDs must match parserconfig.knownEngines.
var parserConfigEngines = []map[string]any{
	{"id": "go-builtin", "name": "builtin", "formats": []string{"pdf", "docx", "xlsx", "pptx", "txt", "md"}},
	{"id": "py-markitdown", "name": "MarkItDown", "formats": []string{"pdf", "docx", "pptx", "xlsx"}},
	{"id": "py-pdfplumber", "name": "pdfplumber", "formats": []string{"pdf"}},
	{"id": "py-docling", "name": "Docling", "formats": []string{"pdf", "docx", "pptx", "xlsx"}},
	{"id": "py-pymupdf", "name": "PyMuPDF (AGPL)", "formats": []string{"pdf"}},
	{"id": "py-calamine", "name": "python-calamine", "formats": []string{"xlsx"}},
	{"id": "py-openpyxl", "name": "openpyxl", "formats": []string{"xlsx"}},
	{"id": "node-mammoth", "name": "Mammoth", "formats": []string{"docx"}},
}

// configuredVisionProviders maps each registered provider to one vision-model
// option. The provider id is the stored value; name and model form the label.
func (s *Server) configuredVisionProviders() []parserconfig.ProviderCatalogItem {
	rows, err := s.St.ListLLMProviders()
	if err != nil {
		return nil
	}
	out := make([]parserconfig.ProviderCatalogItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, parserconfig.ProviderCatalogItem{ID: row.ID, Name: row.Name, Model: row.Model})
	}
	return out
}

// loadParserConfig reads settings hot and always returns a normalized config.
func (s *Server) loadParserConfig() (parserconfig.Config, error) {
	c, err := parserconfig.Parse([]byte(s.St.GetSetting(parserconfig.SettingKey)))
	if err != nil {
		return c, err
	}
	return c.Normalize(), nil
}

// handleGetParserConfig is readable with llm:write (the menu gate) and writable
// only by admins. The policy itself is non-secret and also visible in /settings.
func (s *Server) handleGetParserConfig(c *fiber.Ctx) error {
	if _, err := s.require(c, "llm:write"); err != nil {
		return err
	}
	cfg, err := s.loadParserConfig()
	if err != nil {
		return bodyErr(c, err)
	}
	models := parserconfig.ModelView(s.configuredVisionProviders(), cfg.VisionModels)
	return c.JSON(fiber.Map{
		"config":  cfg,
		"models":  models,
		"engines": parserConfigEngines,
	})
}

// handlePutParserConfig validates the full config before persisting it.
func (s *Server) handlePutParserConfig(c *fiber.Ctx) error {
	u := userOf(c)
	if !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "admin only")
	}
	var cfg parserconfig.Config
	if err := c.BodyParser(&cfg); err != nil {
		return bodyErr(c, errors.New("invalid parser config body"))
	}
	cfg = cfg.Normalize()
	providers := s.configuredVisionProviders()
	providerIDs := make([]string, 0, len(providers))
	for _, provider := range providers {
		providerIDs = append(providerIDs, provider.ID)
	}
	if err := parserconfig.Validate(cfg, providerIDs, cfg.VisionModels); err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err.Error())
	}
	raw, err := cfg.Marshal()
	if err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetSetting(parserconfig.SettingKey, string(raw)); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "settings.update", "setting", 0, parserconfig.SettingKey)
	return c.JSON(fiber.Map{"ok": true})
}
