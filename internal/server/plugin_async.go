// plugin_async.go: background marketplace sync and plugin install.
// POST handlers only validate + persist a queued row; clone, manifest read and
// rev resolution run in a single in-process worker per target. The durable
// status is stored with the row, so the UI can show an item immediately and
// poll until it settles; pending rows are resumed after a restart.
package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
)

type pluginCatalogItem struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

type pluginCatalogPage struct {
	Items     []pluginCatalogItem `json:"items"`
	Total     int                 `json:"total"`
	Page      int                 `json:"page"`
	Size      int                 `json:"size"`
	State     string              `json:"state"`
	Error     string              `json:"error,omitempty"`
	FetchedAt *time.Time          `json:"catalog_fetched_at,omitempty"`
}

type pluginPage struct {
	Items []model.PluginItem `json:"items"`
	Total int64              `json:"total"`
	Page  int                `json:"page"`
	Size  int                `json:"size"`
}

type registryCatalogFetcher func(*model.PluginRegistry) ([]pluginCatalogItem, error)
type pluginRevResolver func(*model.PluginRegistry, string) (string, error)

// claimPluginJob keeps one worker per registry/plugin in this process. A
// second refresh while the first is running is accepted (and resets the
// persisted status) but does not spawn a duplicate clone.
func (s *Server) claimPluginJob(key string) bool {
	s.pluginJobsMu.Lock()
	defer s.pluginJobsMu.Unlock()
	if s.pluginJobs == nil {
		s.pluginJobs = make(map[string]struct{})
	}
	if _, ok := s.pluginJobs[key]; ok {
		return false
	}
	s.pluginJobs[key] = struct{}{}
	return true
}

func (s *Server) releasePluginJob(key string) {
	s.pluginJobsMu.Lock()
	defer s.pluginJobsMu.Unlock()
	delete(s.pluginJobs, key)
}

func (s *Server) startRegistryCatalogSync(id int64) {
	key := fmt.Sprintf("registry:%d", id)
	if !s.claimPluginJob(key) {
		return
	}
	s.goBackground(func() {
		defer s.releasePluginJob(key)
		s.runRegistryCatalogSync(id)
	})
}

func (s *Server) runRegistryCatalogSync(id int64) {
	if err := s.St.UpdateRegistrySync(id, model.PluginStatusDownloading, "", "", nil); err != nil {
		s.logPluginJobError("registry catalog start", id, err)
		return
	}
	reg, err := s.findRegistry(id)
	if err != nil {
		return // source deleted while the job was queued
	}
	fetch := s.registryCatalogFetch
	if fetch == nil {
		fetch = s.fetchPluginCatalog
	}
	items, err := fetch(reg)
	if err != nil {
		s.logPluginJobError("registry catalog fetch", id, err)
		_ = s.St.UpdateRegistrySync(id, model.PluginStatusFailed, err.Error(), "", nil)
		return
	}
	raw, err := json.Marshal(items)
	if err != nil {
		s.logPluginJobError("registry catalog encode", id, err)
		_ = s.St.UpdateRegistrySync(id, model.PluginStatusFailed, err.Error(), "", nil)
		return
	}
	now := store.Now()
	if err := s.St.UpdateRegistrySync(id, model.PluginStatusReady, "", string(raw), &now); err != nil {
		s.logPluginJobError("registry catalog save", id, err)
	}
}

// fetchPluginCatalog clones the source and reads .claude-plugin/marketplace.json.
// The clone is throwaway: only the parsed catalog is persisted.
func (s *Server) fetchPluginCatalog(reg *model.PluginRegistry) ([]pluginCatalogItem, error) {
	tmp, err := s.cloneRegistryTemp(reg)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	data, err := os.ReadFile(filepath.Join(tmp, ".claude-plugin", "marketplace.json"))
	if err != nil {
		return nil, fmt.Errorf("failed to read marketplace.json: %w", err)
	}
	var manifest struct {
		Plugins []pluginCatalogItem `json:"plugins"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("failed to parse marketplace.json: %w", err)
	}
	items := manifest.Plugins
	if items == nil {
		items = []pluginCatalogItem{}
	}
	return items, nil
}

func (s *Server) startPluginInstall(id int64) {
	key := fmt.Sprintf("plugin:%d", id)
	if !s.claimPluginJob(key) {
		return
	}
	s.goBackground(func() {
		defer s.releasePluginJob(key)
		s.runPluginInstall(id)
	})
}

func (s *Server) runPluginInstall(id int64) {
	if err := s.St.MarkPluginJob(id, model.PluginStatusDownloading, "", "", false); err != nil {
		s.logPluginJobError("plugin install start", id, err)
		return
	}
	item, err := s.St.GetPlugin(id)
	if err != nil {
		return // uninstalled while the job was queued
	}
	rev := item.Rev
	switch item.SourceType {
	case "market", "git":
		reg, err := s.findRegistry(item.RegistryID)
		if err != nil {
			s.failPluginInstall(id, fmt.Errorf("registry %d not found", item.RegistryID))
			return
		}
		resolve := s.pluginRevResolver
		if resolve == nil {
			resolve = s.resolvePluginRev
		}
		rev, err = resolve(reg, rev)
		if err != nil {
			s.failPluginInstall(id, err)
			return
		}
	case "local":
		// Local plugins need no clone; the runner validates the directory at
		// materialization time.
	default:
		s.failPluginInstall(id, fmt.Errorf("source_type %q unsupported", item.SourceType))
		return
	}
	if err := s.St.MarkPluginJob(id, model.PluginStatusReady, "", rev, true); err != nil {
		s.logPluginJobError("plugin install save", id, err)
	}
}

func (s *Server) failPluginInstall(id int64, err error) {
	s.logPluginJobError("plugin install", id, err)
	_ = s.St.MarkPluginJob(id, model.PluginStatusFailed, err.Error(), "", false)
}

func (s *Server) logPluginJobError(phase string, id int64, err error) {
	logx.Component(logx.ComponentServer).Warn(fmt.Sprintf("plugin background %s (id=%d) failed: %v", phase, id, err))
}

// resumePluginJobs re-queues rows left pending/downloading by a previous
// process. The in-process job map is empty at boot, so each row gets one
// worker; terminal rows are untouched.
func (s *Server) resumePluginJobs() {
	if s.St == nil {
		return
	}
	regs, err := s.St.ListRegistries()
	if err == nil {
		for _, reg := range regs {
			if reg.Status == model.PluginStatusPending || reg.Status == model.PluginStatusDownloading {
				s.startRegistryCatalogSync(reg.ID)
			}
		}
	}
	plugins, err := s.St.ListPlugins()
	if err == nil {
		for _, p := range plugins {
			if p.Status == model.PluginStatusPending || p.Status == model.PluginStatusDownloading {
				s.startPluginInstall(p.ID)
			}
		}
	}
}

func pluginPageQuery(c *fiber.Ctx) (store.PageQuery, string, bool) {
	rawPage, rawSize := c.Query("page"), c.Query("size")
	q := strings.TrimSpace(c.Query("q"))
	paged := rawPage != "" || rawSize != "" || q != ""
	page, _ := strconv.Atoi(rawPage)
	size, _ := strconv.Atoi(rawSize)
	return store.PageQuery{Page: page, Size: size}.Normalize(), q, paged
}

func (s *Server) handleRefreshPluginRegistry(c *fiber.Ctx) error {
	if _, err := s.require(c, "plugin:write"); err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.findRegistry(id); err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_REGISTRY_NOT_FOUND)
	}
	if err := s.St.UpdateRegistrySync(id, model.PluginStatusPending, "", "", nil); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.startRegistryCatalogSync(id)
	reg, _ := s.findRegistry(id)
	return c.Status(fiber.StatusAccepted).JSON(reg)
}

// handlePluginCatalog serves one page of the persisted catalog. Browsing
// never clones: the background sync owns all network work.
func (s *Server) handlePluginCatalog(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	reg, err := s.findRegistry(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_REGISTRY_NOT_FOUND)
	}
	pq, q, _ := pluginPageQuery(c)
	items := []pluginCatalogItem{}
	if reg.CatalogJSON != "" {
		if err := json.Unmarshal([]byte(reg.CatalogJSON), &items); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	matched := make([]pluginCatalogItem, 0, len(items))
	for _, item := range items {
		if q == "" || strings.Contains(strings.ToLower(item.Name), strings.ToLower(q)) ||
			strings.Contains(strings.ToLower(item.Description), strings.ToLower(q)) {
			matched = append(matched, item)
		}
	}
	start := pq.Offset()
	end := start + pq.Size
	pageItems := []pluginCatalogItem{}
	if start < len(matched) {
		if end > len(matched) {
			end = len(matched)
		}
		pageItems = matched[start:end]
	}
	return c.JSON(pluginCatalogPage{
		Items: pageItems, Total: len(matched), Page: pq.Page, Size: pq.Size,
		State: reg.Status, Error: reg.Error, FetchedAt: reg.CatalogFetchedAt,
	})
}

func (s *Server) handlePlugins(c *fiber.Ctx) error {
	pq, q, paged := pluginPageQuery(c)
	if !paged {
		list, err := s.St.ListPlugins()
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return c.JSON(list)
	}
	rows, total, err := s.St.ListPluginsPage(q, pq.Page, pq.Size)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(pluginPage{Items: rows, Total: total, Page: pq.Page, Size: pq.Size})
}

func (s *Server) handlePluginSummaries(c *fiber.Ctx) error {
	rows, err := s.St.ListPluginSummaries()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(rows)
}

// handleInstallPlugin validates and queues an inventory row. Rev resolution
// (the slow clone) runs in the background; pending rows are disabled so the
// agent runner never materializes a half-installed plugin.
func (s *Server) handleInstallPlugin(c *fiber.Ctx) error {
	u, err := s.require(c, "plugin:write")
	if err != nil {
		return err
	}
	var body model.PluginItem
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		return bodyErr(c, fmt.Errorf("name is required"))
	}
	switch body.SourceType {
	case "market", "git":
		if body.RegistryID <= 0 {
			return bodyErr(c, fmt.Errorf("market/git plugins must specify registry_id"))
		}
		if _, err := s.findRegistry(body.RegistryID); err != nil {
			return bodyErr(c, fmt.Errorf("registry %d not found", body.RegistryID))
		}
	case "local":
		body.RegistryID = 0
	default:
		return bodyErr(c, fmt.Errorf("source_type %q unsupported (must be market|git|local)", body.SourceType))
	}
	body.ID = 0
	body.Status = model.PluginStatusPending
	body.Error = ""
	body.Enabled = false
	body.InstalledBy = u.Name
	if err := s.St.UpsertPlugin(&body); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plugin.install", "plugin", body.ID,
		fmt.Sprintf("%s(%s) rev=%s [queued]", body.Name, body.SourceType, body.Rev))
	s.startPluginInstall(body.ID)
	return c.Status(fiber.StatusAccepted).JSON(body)
}
