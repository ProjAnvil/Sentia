// modeldownload.go: the D9 rembed model download slot — the background
// fetch+load of the neural embedder model, with an in-memory progress slot
// following the storageMigrationSlot precedent (Task 5: Server field + mutex,
// handlers serve copies, never pointers into the slot; terminal states are
// kept so the poller can read the outcome; idle is synthesized by the
// handler, never stored).
//
// Endpoints:
//   - GET /api/settings/embed-model: ALWAYS 200 with the slot state
//     {state: idle|downloading|done|failed, model, bytes, total?, percent?,
//     error?} — "no download" is a normal answer, not an error
//     (handleStorageMigration precedent). percent is derived at serve time
//     from bytes/total and omitted while the total is unknown
//     (indeterminate progress keys off the absent total).
//
// Trigger: handlePutSetting calls maybeStartEmbedModelDownload after an
// llm.embed_provider / llm.embed_model write. A switch to rembed (or a model
// ref change while rembed is active) starts the background task; while it
// runs, vector work keeps using the OLD embedder (the swap-in is the single
// store.SetEmbedder call after a successful load — the retrieval domain
// follows via the VersionedEmbedder contract, so stale vectors are re-embedded
// lazily by domain, not by this task). A switch away from rembed swaps the
// local hash embedder back in synchronously (no download involved; the
// settings never lie about the active provider — D9's hot-reload principle)
// — and an in-flight download whose target went away that way is DISCARDED
// (closed, never swapped in; T8 review). Runner chaining after a settled
// attempt is ownership-guarded by slot identity so two runners can never
// double-run one ref (T8 review).
package server

import (
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/embed"
	"sentia/internal/errcode"
	"sentia/internal/store"
)

// Model download slot states (GET /settings/embed-model): idle is synthesized
// by the handler for "no download since process start", never stored.
const (
	embedModelStateIdle        = "idle"
	embedModelStateDownloading = "downloading"
	embedModelStateDone        = "done"
	embedModelStateFailed      = "failed"
)

// modelDownloadSlot is the in-memory download state served by GET
// /settings/embed-model: one slot per process (settings are a single-admin
// surface), replaced by every accepted trigger and kept after settling so the
// poller can read the terminal state (storageMigrationSlot precedent).
// Guarded by Server.embedModelMu; Err is write-once and shared by copies
// safely.
type modelDownloadSlot struct {
	Kind       string    `json:"kind,omitempty"`
	State      string    `json:"state"`
	Model      string    `json:"model"`
	Dir        string    `json:"dir,omitempty"`
	Bytes      int64     `json:"bytes"`
	Total      int64     `json:"total,omitempty"`
	Phase      string    `json:"phase,omitempty"`
	File       string    `json:"file,omitempty"`
	FilesDone  int       `json:"files_done,omitempty"`
	FilesTotal int       `json:"files_total,omitempty"`
	Err        *scanErr  `json:"error,omitempty"`
	Started    time.Time `json:"-"`
}

// modelDownloadView is the served slot shape plus the serve-time derived
// percent (bytes*100/total, capped at 100; omitted while Total is unknown —
// an indeterminate UI keys off the absent total, not off percent).
type modelDownloadView struct {
	modelDownloadSlot
	Percent int64 `json:"percent,omitempty"`
}

// embedModelLoader downloads then loads one rembed model ref, reporting
// cumulative progress (bytes, total; total 0 = unknown). A Server field in
// the startRunFn shape (scvembed.Runner.startRunField precedent): nil means
// the production default, tests swap in a scripted loader so the slot
// machinery runs without the Hugging Face network. The contract: a returned
// embedder is validated (dimension) and ready for the atomic SetEmbedder
// swap; an error fails the slot and leaves the old embedder in place.
type embedModelLoader func(ref string, progress func(bytes, total int64)) (store.Embedder, error)

// defaultEmbedModelLoader is the production loader: pre-download the weights
// with progress (embed.DownloadToCache — the rembed library exposes no
// progress option, see its implementation note), then load the model (the
// cached Load does no network IO of its own) and guard the vec0 dimension
// contract exactly like the boot path (cmd/sentia checkEmbedderDim): a
// wrong-width model must fail the download slot instead of swapping in and
// breaking every index write.
func defaultEmbedModelLoader(ref string, progress func(bytes, total int64)) (store.Embedder, error) {
	if err := embed.DownloadToCache(ref, progress); err != nil {
		return nil, fmt.Errorf("download %q: %w", ref, err)
	}
	emb, err := embed.NewRembed(ref)
	if err != nil {
		return nil, err
	}
	if emb.Dim() != store.EmbedDim {
		_ = emb.Close()
		return nil, fmt.Errorf("model %q produces %d-dim vectors, but the vec_chunks vec0 table is fixed at %d dimensions (store.EmbedDim); pick a %d-dim model (e.g. %q)",
			ref, emb.Dim(), store.EmbedDim, store.EmbedDim, embed.DefaultRembedRef)
	}
	return emb, nil
}

// handleEmbedModelProgress serves GET /settings/embed-model: the pollable
// slot state, ALWAYS 200 (a 404/error would trip the frontend errcode
// interceptor and "no download yet" is a normal answer). Authorization rides
// the api-group feature:read GET gate like GET /settings.
func (s *Server) handleEmbedModelProgress(c *fiber.Ctx) error {
	s.embedModelMu.Lock()
	var slot *modelDownloadSlot
	if s.embedModelSlot != nil {
		cp := *s.embedModelSlot
		slot = &cp
	}
	s.embedModelMu.Unlock()
	if slot == nil {
		return c.JSON(modelDownloadView{modelDownloadSlot: modelDownloadSlot{
			State: embedModelStateIdle, Model: s.embedModelTargetRef(),
		}})
	}
	v := modelDownloadView{modelDownloadSlot: *slot}
	if v.Total > 0 {
		if p := v.Bytes * 100 / v.Total; p <= 100 {
			v.Percent = p
		} else {
			v.Percent = 100
		}
	}
	return c.JSON(v)
}

// embedModelTargetRef resolves the model ref a rembed download would fetch
// right now: "" when the effective provider is not rembed (empty setting =
// local, selectEmbedder semantics). Hot-reads the settings on every call —
// the trigger and the idle view must agree with what the store holds.
func (s *Server) embedModelTargetRef() string {
	if s.St.GetSetting("llm.embed_provider") != embed.ProviderRembed {
		return ""
	}
	ref := s.St.GetSetting("llm.embed_model")
	if ref == "" {
		ref = embed.DefaultRembedRef
	}
	return ref
}

// rembedVersionDomain is the retrieval domain a loaded rembed model reports
// (RembedEmbedder.Version: "rembed:" + ref, normalized like rembed.Load's
// hf:-prefix stripping).
func rembedVersionDomain(ref string) string {
	return "rembed:" + strings.TrimPrefix(ref, "hf:")
}

// maybeStartEmbedModelDownload runs after a successful llm.embed_provider /
// llm.embed_model PUT: switch-to-rembed and model-ref-change triggers, the
// already-active skip, and the synchronous switch-back-to-local swap.
func (s *Server) maybeStartEmbedModelDownload() {
	ref := s.embedModelTargetRef()
	if ref == "" {
		// Provider not rembed: if a hot-swapped rembed embedder is still
		// active, swap the local hash embedder back in now (nothing to
		// download; a plain provider row must never lie about the engine).
		if strings.HasPrefix(s.St.EmbedderVersion(), "rembed:") {
			s.St.SetEmbedder(embed.NewLocal(store.EmbedDim))
		}
		return
	}
	if s.St.EmbedderVersion() == rembedVersionDomain(ref) {
		return // the target model is already the active embedder
	}
	s.startEmbedModelDownload(ref)
}

// startEmbedModelDownload opens the slot for one download. One task at a
// time: while a download runs, a newer trigger is NOT lost — the runner
// re-reads the settings after it settles and chains to the newest target —
// but it is also not interruptible (the HTTP stream cannot be aborted
// mid-file without risking a torn cache entry). The spawned runner owns the
// slot it is handed; slot identity (pointer) is what later tells it apart
// from a newer runner.
func (s *Server) startEmbedModelDownload(ref string) {
	s.embedModelMu.Lock()
	if s.embedModelSlot != nil && s.embedModelSlot.State == embedModelStateDownloading {
		s.embedModelMu.Unlock()
		return
	}
	slot := &modelDownloadSlot{
		State: embedModelStateDownloading, Model: ref, Started: time.Now(),
	}
	s.embedModelSlot = slot
	s.embedModelMu.Unlock()
	s.goBackground(func() { s.runEmbedModelDownload(ref, slot) })
}

// runEmbedModelDownload is the background task: download+load the ref, then
// perform the one-line atomic swap (store.SetEmbedder) and settle done. After
// settling — success OR failure — the settings are re-read: a target that
// changed while this task ran chains into the next iteration immediately
// (two rapid PUTs, e.g. provider then model from one settings save, must not
// strand the second). Chaining is ownership-guarded (embedModelChainNext):
// a newer runner spawned after this runner's slot settled owns the target
// now, and this one must stop instead of double-running it. A panic is
// contained: it settles the slot instead of killing the process
// (runStorageMigration precedent).
func (s *Server) runEmbedModelDownload(firstRef string, firstSlot *modelDownloadSlot) {
	ref, mySlot := firstRef, firstSlot
	for {
		s.runEmbedModelDownloadOne(ref, mySlot)
		next := s.embedModelChainNext(mySlot, ref)
		if next == "" {
			return
		}
		ref = next
		s.embedModelMu.Lock()
		mySlot = &modelDownloadSlot{
			State: embedModelStateDownloading, Model: ref, Started: time.Now(),
		}
		s.embedModelSlot = mySlot
		s.embedModelMu.Unlock()
	}
}

// embedModelChainNext decides the chaining step after one settled attempt:
// the next ref to download, or "" when this runner must stop. The settings
// re-read happens OUTSIDE embedModelMu (no DB IO under the slot lock), but
// the ownership decision is taken under it: startEmbedModelDownload replaces
// s.embedModelSlot exactly when it spawns a newer runner, so if the settled
// slot is no longer the current pointer, a newer runner owns the target and
// chaining here would double-run it (duplicate fetch, leaked model,
// contradictory terminal state — T8 review).
func (s *Server) embedModelChainNext(settled *modelDownloadSlot, ref string) string {
	next := s.embedModelTargetRef()
	if next == "" || next == ref || s.St.EmbedderVersion() == rembedVersionDomain(next) {
		return ""
	}
	s.embedModelMu.Lock()
	defer s.embedModelMu.Unlock()
	if s.embedModelSlot != settled {
		return "" // superseded by a newer runner; the target is its job now
	}
	return next
}

// runEmbedModelDownloadOne is one download+load+swap attempt for a single
// ref, settling the runner-owned slot.
func (s *Server) runEmbedModelDownloadOne(ref string, mySlot *modelDownloadSlot) {
	defer func() {
		if r := recover(); r != nil {
			s.embedModelFail(mySlot, fmt.Errorf("model download panic: %v", r))
		}
	}()
	loader := s.embedModelLoad
	if loader == nil {
		loader = defaultEmbedModelLoader
	}
	emb, err := loader(ref, func(bytes, total int64) {
		s.embedModelSet(mySlot, func(slot *modelDownloadSlot) { slot.Bytes, slot.Total = bytes, total })
	})
	if err != nil {
		s.embedModelFail(mySlot, err)
		return
	}
	// Provider-switch discard (T8 review): the settings may have moved off
	// rembed — or to another ref — while the download ran. A PUT of
	// llm.embed_provider=local has already swapped the local embedder in, so
	// swapping this model in NOW would resurrect a provider the user just
	// switched away from. Close and discard instead; the slot settles failed
	// with the reason, and the chain step (if the target merely moved to a
	// new ref) fetches the newest one.
	if s.embedModelTargetRef() != ref {
		if c, ok := emb.(interface{ Close() error }); ok {
			_ = c.Close()
		}
		s.embedModelFail(mySlot, fmt.Errorf(
			"model %q loaded but discarded: the embed settings changed (llm.embed_provider left rembed or the model ref moved) while the download was running", ref))
		return
	}
	// The atomic swap-in: until this instant every Embed call kept using the
	// old provider; from here on new work picks up the new model and the
	// retrieval domain (rembed:<ref>) follows it. SetEmbedder stores through
	// an atomic pointer (store.Embedder), so concurrent Embed calls are
	// race-free.
	s.St.SetEmbedder(emb)
	doneRef := ref
	s.embedModelSet(mySlot, func(slot *modelDownloadSlot) {
		slot.State = embedModelStateDone
		slot.Model = doneRef
	})
}

// embedModelSet mutates the runner-owned slot under the lock; a no-op once
// the slot is no longer current or no longer running (migrateSet precedent,
// tightened to slot identity by the T8 review).
func (s *Server) embedModelSet(slot *modelDownloadSlot, fn func(*modelDownloadSlot)) {
	s.embedModelMu.Lock()
	defer s.embedModelMu.Unlock()
	if s.embedModelSlot == slot && slot.State == embedModelStateDownloading {
		fn(slot)
	}
}

// embedModelFail settles the runner-owned slot on failed with the flattened
// raw error string, coded EMBED_MODEL_DOWNLOAD_FAILED — the async failure
// surface: the PUT never fails for download problems, everything is read via
// GET (STORAGE_MIGRATION_FAILED precedent).
func (s *Server) embedModelFail(slot *modelDownloadSlot, err error) {
	s.embedModelMu.Lock()
	defer s.embedModelMu.Unlock()
	if s.embedModelSlot != slot || slot.State != embedModelStateDownloading {
		return
	}
	slot.State = embedModelStateFailed
	slot.Err = &scanErr{
		Code:    string(errcode.EMBED_MODEL_DOWNLOAD_FAILED),
		Message: flattenErrMessage(err.Error()),
	}
}
