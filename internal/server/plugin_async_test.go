// plugin_async_test.go: HTTP contract tests for async plugin management.
// The injected seams block on channels so the tests prove POST returns before
// clone/resolve work finishes, then release the work and poll the persisted status.
package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

func pluginAsyncResp(t *testing.T, app *fiber.App, token, method, path string, body any) (int, string) {
	t.Helper()
	return designReq(t, app, token, method, path, body)
}

func waitForRegistryStatus(t *testing.T, s *Server, id int64, want string) model.PluginRegistry {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		list, err := s.St.ListRegistries()
		if err != nil {
			t.Fatalf("ListRegistries: %v", err)
		}
		for _, reg := range list {
			if reg.ID == id && reg.Status == want {
				return reg
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("registry %d never reached status %q", id, want)
	return model.PluginRegistry{}
}

func waitForPluginStatus(t *testing.T, s *Server, id int64, want string) model.PluginItem {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		p, err := s.St.GetPlugin(id)
		if err == nil && p.Status == want {
			return *p
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("plugin %d never reached status %q", id, want)
	return model.PluginItem{}
}

func TestPluginRegistryAddIsAsyncAndCatalogPaginated(t *testing.T) {
	s, st, app, token := designTestApp(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	s.registryCatalogFetch = func(reg *model.PluginRegistry) ([]pluginCatalogItem, error) {
		started <- struct{}{}
		<-release
		items := make([]pluginCatalogItem, 250)
		for i := range items {
			items[i] = pluginCatalogItem{Name: fmt.Sprintf("plugin-%03d", i+1), Version: "1.0.0", Description: "demo"}
		}
		return items, nil
	}

	type result struct {
		code int
		body string
	}
	ch := make(chan result, 1)
	go func() {
		code, body := pluginAsyncResp(t, app, token, fiber.MethodPost, "/api/plugin-registries", map[string]string{
			"name": "large-market", "git_url": "https://example.test/market.git",
		})
		ch <- result{code, body}
	}()
	var posted result
	select {
	case posted = <-ch:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("POST /plugin-registries waited for the catalog fetch")
	}
	if posted.code != fiber.StatusCreated {
		t.Fatalf("POST registry status = %d, want 201; body=%s", posted.code, posted.body)
	}
	var reg model.PluginRegistry
	if err := json.Unmarshal([]byte(posted.body), &reg); err != nil {
		t.Fatalf("decode registry body: %v; body=%s", err, posted.body)
	}
	if reg.Status != model.PluginStatusPending {
		t.Fatalf("registry status = %q, want %q", reg.Status, model.PluginStatusPending)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("catalog fetch never started")
	}
	close(release)

	ready := waitForRegistryStatus(t, s, reg.ID, model.PluginStatusReady)
	if ready.CatalogJSON == "" {
		t.Fatal("ready registry must persist its catalog")
	}

	code, body := pluginAsyncResp(t, app, token, fiber.MethodGet,
		fmt.Sprintf("/api/plugin-registries/%d/catalog?page=2&size=100", reg.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("catalog page status = %d, want 200; body=%s", code, body)
	}
	var env struct {
		Items []pluginCatalogItem `json:"items"`
		Total int                 `json:"total"`
		Page  int                 `json:"page"`
		Size  int                 `json:"size"`
		State string              `json:"state"`
		Error string              `json:"error,omitempty"`
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decode catalog page: %v; body=%s", err, body)
	}
	if env.Total != 250 || env.Page != 2 || env.Size != 100 || len(env.Items) != 100 {
		t.Fatalf("catalog page = total %d page %d size %d items %d, want 250/2/100/100", env.Total, env.Page, env.Size, len(env.Items))
	}
	if env.Items[0].Name != "plugin-101" {
		t.Fatalf("catalog page 2 first item = %q, want plugin-101", env.Items[0].Name)
	}
	if env.State != model.PluginStatusReady {
		t.Fatalf("catalog state = %q, want %q", env.State, model.PluginStatusReady)
	}

	code, body = pluginAsyncResp(t, app, token, fiber.MethodGet,
		fmt.Sprintf("/api/plugin-registries/%d/catalog?page=1&size=20&q=plugin-02", reg.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("catalog q status = %d; body=%s", code, body)
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decode catalog q: %v", err)
	}
	if env.Total != 10 {
		t.Fatalf("catalog q total = %d, want 10", env.Total)
	}
	if _, err := st.GetPluginByName("plugin-101"); err == nil {
		t.Fatal("browsing a catalog must not install plugins")
	}
}

func TestPluginInstallIsAsyncAndListPaginated(t *testing.T) {
	s, st, app, token := designTestApp(t)
	reg := &model.PluginRegistry{Name: "market", GitURL: "https://example.test/market.git", Status: model.PluginStatusReady}
	if err := st.CreateRegistry(reg); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	s.pluginRevResolver = func(got *model.PluginRegistry, rev string) (string, error) {
		started <- struct{}{}
		<-release
		return strings.Repeat("a", 40), nil
	}

	type result struct {
		code int
		body string
	}
	ch := make(chan result, 1)
	go func() {
		code, body := pluginAsyncResp(t, app, token, fiber.MethodPost, "/api/plugins", map[string]any{
			"name": "alpha", "registry_id": reg.ID, "source_type": "market",
			"version": "v1", "rev": "HEAD",
		})
		ch <- result{code, body}
	}()
	var posted result
	select {
	case posted = <-ch:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("POST /plugins waited for rev resolution")
	}
	if posted.code != fiber.StatusAccepted {
		t.Fatalf("POST plugin status = %d, want 202; body=%s", posted.code, posted.body)
	}
	var item model.PluginItem
	if err := json.Unmarshal([]byte(posted.body), &item); err != nil {
		t.Fatalf("decode plugin body: %v; body=%s", err, posted.body)
	}
	if item.Status != model.PluginStatusPending || item.Enabled {
		t.Fatalf("pending plugin = status %q enabled %v, want pending/false", item.Status, item.Enabled)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("plugin install job never started")
	}

	code, body := pluginAsyncResp(t, app, token, fiber.MethodGet, "/api/plugins?page=1&size=1", nil)
	if code != fiber.StatusOK {
		t.Fatalf("plugins page status = %d; body=%s", code, body)
	}
	var env struct {
		Items []model.PluginItem `json:"items"`
		Total int                `json:"total"`
		Page  int                `json:"page"`
		Size  int                `json:"size"`
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decode plugins page: %v; body=%s", err, body)
	}
	if env.Total != 1 || len(env.Items) != 1 {
		t.Fatalf("plugins page = total %d items %d, want 1/1", env.Total, len(env.Items))
	}
	if env.Items[0].Status != model.PluginStatusPending && env.Items[0].Status != model.PluginStatusDownloading {
		t.Fatalf("plugins page status = %q, want pending or downloading", env.Items[0].Status)
	}

	code, body = pluginAsyncResp(t, app, token, fiber.MethodPatch,
		fmt.Sprintf("/api/plugins/%d", item.ID), map[string]bool{"enabled": true})
	if code != fiber.StatusConflict {
		t.Fatalf("toggle pending plugin status = %d, want 409; body=%s", code, body)
	}

	close(release)
	ready := waitForPluginStatus(t, s, item.ID, model.PluginStatusReady)
	if !ready.Enabled || ready.Rev != strings.Repeat("a", 40) {
		t.Fatalf("ready plugin = enabled %v rev %q, want true/%s", ready.Enabled, ready.Rev, strings.Repeat("a", 40))
	}

	code, body = pluginAsyncResp(t, app, token, fiber.MethodGet, "/api/plugins", nil)
	if code != fiber.StatusOK {
		t.Fatalf("legacy plugins list status = %d; body=%s", code, body)
	}
	if strings.HasPrefix(strings.TrimSpace(body), "{") {
		t.Fatalf("bare plugin list must stay an array without page params; body=%s", body)
	}
}

func TestPluginRegistryRefreshFailureKeepsPreviousCatalog(t *testing.T) {
	s, st, app, token := designTestApp(t)
	reg := &model.PluginRegistry{
		Name: "market", GitURL: "https://example.test/market.git", Status: model.PluginStatusReady,
		CatalogJSON: `[{"name":"kept","version":"1","description":""}]`,
	}
	if err := st.CreateRegistry(reg); err != nil {
		t.Fatal(err)
	}
	s.registryCatalogFetch = func(*model.PluginRegistry) ([]pluginCatalogItem, error) {
		return nil, fmt.Errorf("upstream down")
	}
	code, body := pluginAsyncResp(t, app, token, fiber.MethodPost,
		fmt.Sprintf("/api/plugin-registries/%d/refresh", reg.ID), nil)
	if code != fiber.StatusAccepted {
		t.Fatalf("refresh status = %d, want 202; body=%s", code, body)
	}
	failed := waitForRegistryStatus(t, s, reg.ID, model.PluginStatusFailed)
	if failed.Error == "" {
		t.Fatal("failed registry must persist an error message")
	}
	if failed.CatalogJSON == "" || !strings.Contains(failed.CatalogJSON, "kept") {
		t.Fatalf("failed refresh must keep the previous catalog, got %q", failed.CatalogJSON)
	}
}
