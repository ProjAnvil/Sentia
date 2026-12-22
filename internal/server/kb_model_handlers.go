// kb_model_handlers.go: the kbcli model provisioning surface used by the
// Settings → Knowledge base → Models pane. kbcli v0.6 provisions embedders
// and cross-encoders through one kind-aware API; this layer keeps one pollable
// slot per process and writes shared progress state through the engine.
//
// Endpoints:
//   - GET  /api/kb/models: always 200 with the slot state
//   - POST /api/kb/models: start provisioning one model (kb:write)
package server

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	kbmodel "github.com/ProjAnvil/kbcli/engine/model"
	"github.com/gofiber/fiber/v2"

	"sentia/internal/embed"
	"sentia/internal/errcode"
	"sentia/internal/kb"
)

// KBModelService is the kbcli provisioning slice exposed by kbengine.Service.
// Keeping it an interface lets handler tests avoid loading real models.
type KBModelService interface {
	ModelSpec(kind kbmodel.Kind, ref, dir string) (kbmodel.Spec, error)
	EnsureModel(ctx context.Context, spec kbmodel.Spec, progress func(kbmodel.Progress)) ([]kbmodel.Status, error)
	ModelStatus(spec kbmodel.Spec) ([]kbmodel.Status, error)
}

type modelEnsureFunc func(ctx context.Context, spec kbmodel.Spec, progress func(kbmodel.Progress)) ([]kbmodel.Status, error)

// handleKBModelProgress is always 200: "no download yet" is a normal answer,
// not an error (handleEmbedModelProgress precedent). A kind is accepted so
// the Models pane can poll embedder and reranker state independently.
func (s *Server) handleKBModelProgress(c *fiber.Ctx) error {
	kind, err := parseKBModelKind(c.Query("kind"))
	if err != nil {
		kind = kbmodel.Embedder
	}
	projectID, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ref := strings.TrimSpace(c.Query("model"))
	dir := strings.TrimSpace(c.Query("dir"))
	slot := s.copyKBModelSlot(kind)
	if slot == nil {
		slot = s.kbModelIdle(kind, ref, dir, projectID)
	}
	v := modelDownloadView{modelDownloadSlot: *slot}
	v.Percent = kbModelPercent(*slot)
	return c.JSON(v)
}

func (s *Server) copyKBModelSlot(kind kbmodel.Kind) *modelDownloadSlot {
	s.kbModelMu.Lock()
	defer s.kbModelMu.Unlock()
	if s.kbModelSlot == nil || (s.kbModelSlot.Kind != "" && s.kbModelSlot.Kind != string(kind)) {
		return nil
	}
	cp := *s.kbModelSlot
	return &cp
}

// kbModelIdle builds the always-200 answer when no job has run in this
// process. If the engine can report a state, a completed or in-flight
// download stays visible after a reload or in another process.
func (s *Server) kbModelIdle(kind kbmodel.Kind, ref, dir string, projectID int64) *modelDownloadSlot {
	slot := &modelDownloadSlot{
		Kind:  string(kind),
		State: embedModelStateIdle,
		Model: s.defaultKBModelRef(kind, ref, projectID),
		Dir:   dir,
	}
	if s.KBModels == nil {
		return slot
	}
	if dir == "" && kind == kbmodel.Reranker {
		dir = s.defaultKBRerankDir(projectID)
	}
	spec, err := s.KBModels.ModelSpec(kind, slot.Model, dir)
	if err != nil {
		return slot
	}
	slot.Model = spec.Ref
	slot.Dir = spec.Dir
	statuses, err := s.KBModels.ModelStatus(spec)
	if err != nil || len(statuses) == 0 {
		return slot
	}
	status := statuses[0]
	switch status.State {
	case "installed", "done":
		slot.State = embedModelStateDone
		slot.Bytes = status.Downloaded
		slot.Total = status.Total
	case "downloading":
		slot.State = embedModelStateDownloading
		slot.Bytes = status.Downloaded
		slot.Total = status.Total
		slot.File = status.File
	case "incomplete", "failed":
		slot.State = embedModelStateFailed
		slot.Err = &scanErr{Code: string(errcode.KB_MODEL_DOWNLOAD_FAILED), Message: "model download is incomplete; retry"}
	}
	return slot
}

func kbModelPercent(slot modelDownloadSlot) int64 {
	if slot.State == embedModelStateDone {
		return 100
	}
	if slot.Total <= 0 || slot.Bytes <= 0 {
		return 0
	}
	percent := slot.Bytes * 100 / slot.Total
	if percent > 100 {
		return 100
	}
	return percent
}

// defaultKBModelRef picks the ref shown before a download. Embedder follows
// llm.embed_model; reranker follows the effective kb.rerank_model setting.
func (s *Server) defaultKBModelRef(kind kbmodel.Kind, ref string, projectID int64) string {
	if strings.TrimSpace(ref) != "" {
		return strings.TrimSpace(ref)
	}
	if kind == kbmodel.Reranker {
		settings, err := s.St.KBProjectSettings(projectID)
		if err == nil && strings.TrimSpace(settings["rerank_model"]) != "" {
			return strings.TrimSpace(settings["rerank_model"])
		}
		return kbmodel.DefaultRef(kbmodel.Reranker)
	}
	current := s.St.GetSetting("llm.embed_model")
	if s.St.GetSetting("llm.embed_provider") == embed.ProviderRembed && strings.TrimSpace(current) != "" {
		return current
	}
	return embed.DefaultRembedRef
}

func (s *Server) defaultKBRerankDir(projectID int64) string {
	settings, err := s.St.KBProjectSettings(projectID)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(settings["rerank_model_dir"])
}

func parseKBModelKind(value string) (kbmodel.Kind, error) {
	switch strings.TrimSpace(value) {
	case "", "embedder":
		return kbmodel.Embedder, nil
	case "reranker":
		return kbmodel.Reranker, nil
	default:
		return "", errors.New("kind must be embedder or reranker")
	}
}

// handleKBModelEnsure starts one provisioning job. The model ref is explicit:
// the endpoint never guesses a remote target from the caller's environment.
func (s *Server) handleKBModelEnsure(c *fiber.Ctx) error {
	if _, err := s.require(c, "kb:write"); err != nil {
		return err
	}
	var body struct {
		Kind      string `json:"kind"`
		Model     string `json:"model"`
		Dir       string `json:"dir"`
		ProjectID int64  `json:"project_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	kind, err := parseKBModelKind(body.Kind)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err.Error())
	}
	u := userOf(c)
	if body.ProjectID > 0 {
		if _, err := s.requireProject(c, "kb:write", body.ProjectID); err != nil {
			return err
		}
	}
	ref := s.defaultKBModelRef(kind, body.Model, body.ProjectID)
	dir := strings.TrimSpace(body.Dir)
	if dir == "" && kind == kbmodel.Reranker {
		dir = s.defaultKBRerankDir(body.ProjectID)
	}
	spec, err := s.modelSpec(kind, ref, dir)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err.Error())
	}

	s.kbModelMu.Lock()
	if s.kbModelSlot != nil && s.kbModelSlot.State == embedModelStateDownloading {
		s.kbModelMu.Unlock()
		return errcode.Fail(c, errcode.CONFLICT, "a model download is already running")
	}
	slot := &modelDownloadSlot{
		Kind:    string(kind),
		State:   embedModelStateDownloading,
		Model:   spec.Ref,
		Dir:     spec.Dir,
		Started: time.Now(),
	}
	s.kbModelSlot = slot
	s.kbModelMu.Unlock()

	s.goBackground(func() { s.runKBModelEnsure(spec, slot, body.ProjectID, u.ID) })
	return c.JSON(fiber.Map{"accepted": true, "kind": kind, "model": spec.Ref, "dir": spec.Dir})
}

func (s *Server) modelSpec(kind kbmodel.Kind, ref, dir string) (kbmodel.Spec, error) {
	if s.KBModels != nil {
		return s.KBModels.ModelSpec(kind, ref, dir)
	}
	return kbmodel.Spec{}, errcode.New(errcode.KB_ENGINE_UNAVAILABLE)
}

func (s *Server) runKBModelEnsure(spec kbmodel.Spec, slot *modelDownloadSlot, projectID, userID int64) {
	defer func() {
		if r := recover(); r != nil {
			s.settleKBModel(slot, fmt.Errorf("model provisioning panic: %v", r))
		}
	}()
	ensure := s.kbModelEnsure
	if ensure == nil && s.KBModels != nil {
		ensure = s.KBModels.EnsureModel
	}
	if ensure == nil {
		s.settleKBModel(slot, errcode.New(errcode.KB_ENGINE_UNAVAILABLE))
		return
	}
	_, err := ensure(context.Background(), spec, func(p kbmodel.Progress) {
		s.kbModelMu.Lock()
		if s.kbModelSlot == slot {
			slot.Kind = string(p.Kind)
			slot.Bytes = p.Downloaded
			slot.Total = p.Total
			slot.Phase = p.Phase
			slot.File = p.File
			slot.FilesDone = p.FilesDone
			slot.FilesTotal = p.FilesTotal
		}
		s.kbModelMu.Unlock()
	})
	if err == nil && spec.Kind == kbmodel.Reranker && projectID > 0 {
		err = s.persistKBRerankModel(projectID, userID, spec)
	}
	s.settleKBModel(slot, err)
}

// persistKBRerankModel points the project's aikit reranker at the downloaded
// tree. Without rerank_model_dir the engine fails open, so the download would
// otherwise have no effect on retrieval.
func (s *Server) persistKBRerankModel(projectID, userID int64, spec kbmodel.Spec) error {
	values := map[string]string{
		"rerank_model":     spec.Ref,
		"rerank_model_dir": spec.Dir,
	}
	if issues := kb.ValidateConfigValues(values); len(issues) > 0 {
		return errcode.New(errcode.KB_SETTINGS_INVALID)
	}
	if err := s.St.SetKBProjectSettings(projectID, values, userID); err != nil {
		return errcode.New(errcode.KB_SETTINGS_INVALID)
	}
	s.St.Audit(userID, "", "kb.model.download", "kb", projectID,
		"kind=reranker model="+spec.Ref)
	return nil
}

func (s *Server) settleKBModel(slot *modelDownloadSlot, err error) {
	s.kbModelMu.Lock()
	defer s.kbModelMu.Unlock()
	if s.kbModelSlot != slot {
		return
	}
	if err != nil {
		code := kbModelErrorCode(err)
		slot.State = embedModelStateFailed
		slot.Err = &scanErr{Code: string(code), Message: err.Error()}
		return
	}
	slot.State = embedModelStateDone
	slot.Bytes = slot.Total
}

func kbModelErrorCode(err error) errcode.Code {
	var engineErr *engine.Error
	if errors.As(err, &engineErr) && engineErr.Code == engine.CodeDownloadFailed {
		return errcode.KB_MODEL_DOWNLOAD_FAILED
	}
	if code := errcode.CodeOf(err); code != "" {
		return code
	}
	return errcode.KB_MODEL_DOWNLOAD_FAILED
}
