package kbengine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	kbmodel "github.com/ProjAnvil/kbcli/engine/model"

	"sentia/internal/embed"
	"sentia/internal/kbremote"
)

// RemoteConfigFunc reads the host-owned remote model configuration on demand.
// A nil function means the process has no remote models.
type RemoteConfigFunc func() (kbremote.Config, kbremote.Secrets)

// Service owns the kbcli engine used by Sentia's knowledge base features.
// The model cache and the progress state file are host-owned values; no
// process environment is written. The engine pointer is guarded so a remote
// configuration change can replace it without restarting the process.
type Service struct {
	Engine    *engine.Engine
	mu        sync.RWMutex
	opts      engine.Options
	baseOpts  engine.Options
	remote    RemoteConfigFunc
	cacheDir  string
	stateFile string
	stateMu   sync.Mutex
	fetch     kbmodel.FetchFunc
}

// Open creates a Service over one engine. An empty cacheDir resolves to the
// rembed cache root, so engine downloads and Sentia's own embedder load use
// the same files. A negative workers count maps to zero so the engine applies
// its own default. Model downloads are enabled with kbcli's built-in model
// component: it provisions both embedders and cross-encoders, verifies the
// pinned files, and reports byte progress. The host wraps that fetch to write
// kbcli's cross-process state file.
func Open(cacheDir string, workers int) (*Service, error) {
	return OpenWithRemote(cacheDir, workers, nil)
}

// OpenWithRemote creates a Service that reads remote model configuration from
// remote. kbcli fixes engine.Options at Open, so Reconfigure replaces the whole
// engine when the host changes an embeddings endpoint or its credentials.
func OpenWithRemote(cacheDir string, workers int, remote RemoteConfigFunc) (*Service, error) {
	if workers < 0 {
		workers = 0
	}
	if strings.TrimSpace(cacheDir) == "" {
		resolved, err := embed.CacheDir()
		if err != nil {
			return nil, err
		}
		cacheDir = resolved
	}
	cacheDir, err := filepath.Abs(cacheDir)
	if err != nil {
		return nil, fmt.Errorf("kbengine: resolve model cache %q: %w", cacheDir, err)
	}
	s := &Service{
		cacheDir:  cacheDir,
		stateFile: filepath.Join(cacheDir, "download-state.json"),
		remote:    remote,
	}
	s.fetch = func(ctx context.Context, spec kbmodel.Spec, progress func(kbmodel.Progress)) error {
		return kbmodel.Fetch(ctx, spec, progress)
	}
	s.baseOpts = engine.Options{
		CacheDir:       cacheDir,
		Workers:        workers,
		AllowDownload:  true,
		ModelStateFile: s.stateFile,
		ModelFetch: func(ctx context.Context, spec kbmodel.Spec, progress func(kbmodel.Progress)) error {
			writer := &downloadStateWriter{path: s.stateFile, spec: spec}
			err := s.fetch(ctx, spec, func(p kbmodel.Progress) {
				writer.write(p)
				if progress != nil {
					progress(p)
				}
			})
			if err != nil {
				writer.fail()
				return err
			}
			writer.clear()
			return nil
		},
	}
	opts := s.options()
	e, err := engine.Open(opts)
	if err != nil {
		return nil, err
	}
	s.Engine = e
	s.opts = opts
	return s, nil
}

// options overlays the current remote configuration on the base options.
func (s *Service) options() engine.Options {
	opts := s.baseOpts
	if s.remote != nil {
		cfg, sec := s.remote()
		cfg.ApplyToOptions(&opts, sec)
	}
	return opts
}

// Reconfigure opens a fresh engine over the current remote configuration and
// swaps it in. The write lock waits for in-flight searches and index jobs to
// finish, then releases the old engine's loaded models.
func (s *Service) Reconfigure() error {
	opts := s.options()
	next, err := engine.Open(opts)
	if err != nil {
		return err
	}
	s.mu.Lock()
	old := s.Engine
	s.Engine = next
	s.opts = opts
	if old != nil {
		_ = old.Close()
	}
	s.mu.Unlock()
	return nil
}

// Status, Update, Index and Search delegate to the current engine, so the
// scheduler and the retrieval seam hold one stable Service for the process.
func (s *Service) Status(ctx context.Context, kbs []engine.KB, req engine.StatusRequest) ([]engine.KBStatus, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Engine.Status(ctx, kbs, req)
}

func (s *Service) Update(ctx context.Context, kb engine.KB, target, sourceTag string, progress func(engine.Progress)) (engine.IndexInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Engine.Update(ctx, kb, target, sourceTag, progress)
}

func (s *Service) Index(ctx context.Context, kb engine.KB, opts engine.IndexOptions, progress func(engine.Progress)) (engine.IndexInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Engine.Index(ctx, kb, opts, progress)
}

func (s *Service) Search(ctx context.Context, req engine.SearchRequest) (engine.SearchOutcome, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Engine.Search(ctx, req)
}

// ModelSpec resolves one download target. Embedder refs may name a local
// directory or a Hugging Face org/name id. Reranker refs name a cross-encoder,
// as a bare name or an org/name id; an empty dir selects the managed cache.
func (s *Service) ModelSpec(kind kbmodel.Kind, ref, dir string) (kbmodel.Spec, error) {
	ref = strings.TrimSpace(ref)
	switch kind {
	case kbmodel.Embedder:
		if ref == "" {
			ref = embed.DefaultRembedRef
		}
		if filepath.IsAbs(ref) {
			info, err := os.Stat(ref)
			if err != nil || !info.IsDir() {
				return kbmodel.Spec{}, fmt.Errorf("kbengine: local embedder dir %q is not available", ref)
			}
			spec := kbmodel.Spec{Kind: kind, Ref: ref, Dir: ref}
			if !kbmodel.Complete(spec) {
				return kbmodel.Spec{}, fmt.Errorf("kbengine: local embedder dir %q is incomplete; download a Hugging Face ref instead", ref)
			}
			return spec, nil
		}
		name := strings.TrimPrefix(ref, "hf:")
		if !validHubRef(name, 2) {
			return kbmodel.Spec{}, fmt.Errorf("kbengine: invalid embedder ref %q (want org/name)", ref)
		}
		return kbmodel.Spec{
			Kind: kind,
			Ref:  ref,
			Dir:  filepath.Join(s.cacheDir, strings.ReplaceAll(name, "/", "--")),
		}, nil
	case kbmodel.Reranker:
		if ref == "" {
			ref = kbmodel.DefaultRef(kbmodel.Reranker)
		}
		name := strings.TrimPrefix(ref, "hf:")
		if !validHubRef(name, 0) {
			return kbmodel.Spec{}, fmt.Errorf("kbengine: invalid reranker ref %q (want name or org/name)", ref)
		}
		dir = strings.TrimSpace(dir)
		if dir == "" {
			dir = filepath.Join(s.cacheDir, "rerank", strings.ReplaceAll(name, "/", "--"))
		}
		dir, err := filepath.Abs(dir)
		if err != nil {
			return kbmodel.Spec{}, fmt.Errorf("kbengine: invalid reranker dir %q: %w", dir, err)
		}
		return kbmodel.Spec{Kind: kind, Ref: name, Dir: dir}, nil
	default:
		return kbmodel.Spec{}, fmt.Errorf("kbengine: unknown model kind %q", kind)
	}
}

// validHubRef accepts bare names when maxParts is zero, and exactly maxParts
// segments otherwise. Absolute paths, parent segments and separators other
// than "/" are refused before they reach a download URL or a cache path.
func validHubRef(ref string, maxParts int) bool {
	if ref == "" || strings.ContainsAny(ref, `\:`) || strings.HasPrefix(ref, "/") || strings.Contains(ref, "..") {
		return false
	}
	parts := strings.Split(ref, "/")
	if maxParts > 0 && len(parts) != maxParts {
		return false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// EnsureModel provisions one model through the engine and writes progress to
// the shared state file. It never loads the model into memory.
func (s *Service) EnsureModel(ctx context.Context, spec kbmodel.Spec, progress func(kbmodel.Progress)) ([]kbmodel.Status, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return engine.EnsureModels(ctx, s.opts, []kbmodel.Spec{spec}, progress)
}

// ModelStatus reports one model's state without downloading anything. A
// state file written by another process turns a missing model into
// downloading or incomplete.
func (s *Service) ModelStatus(spec kbmodel.Spec) ([]kbmodel.Status, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	statuses := s.Engine.ModelStatus([]kbmodel.Spec{spec})
	if statuses == nil {
		return nil, errors.New("kbengine: engine is closed")
	}
	return statuses, nil
}

// downloadStateWriter throttles state writes to one every 200 ms. A failed
// fetch leaves an incomplete state so another process can see the failure.
type downloadStateWriter struct {
	path  string
	spec  kbmodel.Spec
	mu    sync.Mutex
	last  kbmodel.Progress
	wrote time.Time
}

func (w *downloadStateWriter) write(p kbmodel.Progress) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.last = p
	now := time.Now()
	if !w.wrote.IsZero() && now.Sub(w.wrote) < 200*time.Millisecond {
		return
	}
	w.wrote = now
	_ = kbmodel.WriteState(w.path, w.state("downloading", p))
}

func (w *downloadStateWriter) fail() {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = kbmodel.WriteState(w.path, w.state("incomplete", w.last))
}

func (w *downloadStateWriter) clear() {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = os.Remove(w.path)
}

func (w *downloadStateWriter) state(state string, p kbmodel.Progress) kbmodel.State {
	return kbmodel.State{
		Kind:       w.spec.Kind,
		Model:      w.spec.Ref,
		State:      state,
		Downloaded: p.Downloaded,
		Total:      p.Total,
		File:       p.File,
		UpdatedAt:  time.Now().UTC(),
	}
}

// Close releases the engine and every model it has loaded.
func (s *Service) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Engine == nil {
		return nil
	}
	return s.Engine.Close()
}

// KB builds one engine KB from host-owned paths. An empty index path lets the
// engine use its default <root>/.kbvec location.
func (s *Service) KB(id, root, index string) engine.KB {
	return engine.KB{ID: id, Root: root, IndexPath: index}
}
