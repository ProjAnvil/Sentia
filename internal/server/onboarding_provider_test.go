package server

import (
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/secrets"
)

func onboardingLLMStep(t *testing.T, app *fiber.App, token string) map[string]any {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", "/api/onboarding", nil)
	if code != fiber.StatusOK {
		t.Fatalf("onboarding = %d %s", code, raw)
	}
	body := llmProviderParse(t, raw)
	steps, _ := body["steps"].([]any)
	for _, item := range steps {
		step, _ := item.(map[string]any)
		if step["key"] == "llm" {
			return step
		}
	}
	t.Fatalf("onboarding response has no llm step: %s", raw)
	return nil
}

func TestOnboardingLLMStepUsesProviderRegistry(t *testing.T) {
	s, st, app, token := designTestApp(t)
	if step := onboardingLLMStep(t, app, token); step["done"] != false {
		t.Fatalf("no provider should leave llm step undone: %v", step)
	}
	vault, err := secrets.New(s.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetVault(vault)
	p := model.LLMProvider{ID: "p1", Name: "primary", BaseURL: "https://primary.test/v1", Model: "m"}
	if err := st.CreateLLMProvider(&p, "key"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetGlobalLLMProvider(p.ID); err != nil {
		t.Fatal(err)
	}
	if step := onboardingLLMStep(t, app, token); step["done"] != true {
		t.Fatalf("global provider should complete llm step: %v", step)
	}
}
