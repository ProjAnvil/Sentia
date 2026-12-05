package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/secrets"
)

func TestShardReviseUsesRegistryProvider(t *testing.T) {
	s, st, app, admin := designTestApp(t)
	vault, err := secrets.New(s.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetVault(vault)

	var gotModel, gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, gotAuth = body.Model, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"revised"}}]}`)
	}))
	defer upstream.Close()

	provider := model.LLMProvider{ID: "p1", Name: "primary", BaseURL: upstream.URL, Model: "revise-model"}
	if err := st.CreateLLMProvider(&provider, "revise-key"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetGlobalLLMProvider(provider.ID); err != nil {
		t.Fatal(err)
	}

	project := &model.Project{Name: "p"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	feature := &model.Feature{ProjectID: project.ID, Title: "f"}
	if err := st.CreateFeature(feature); err != nil {
		t.Fatal(err)
	}
	sr := &model.SystemRequirement{FeatureID: feature.ID, Title: "sr"}
	if err := st.CreateSystemRequirement(sr); err != nil {
		t.Fatal(err)
	}

	code, raw := designReq(t, app, admin, "POST",
		fmt.Sprintf("/api/system-requirements/%d/revise", sr.ID),
		map[string]any{"kind": "spec", "message": "revise it"})
	if code != fiber.StatusOK || !strings.Contains(raw, "revised") {
		t.Fatalf("revise = %d %s", code, raw)
	}
	if gotModel != "revise-model" || gotAuth != "Bearer revise-key" {
		t.Fatalf("upstream model=%q auth=%q", gotModel, gotAuth)
	}
}
