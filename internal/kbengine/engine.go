package kbengine

import "github.com/ProjAnvil/kbcli/engine"

// Service owns the kbcli engine used by Sentia's knowledge base features.
type Service struct {
	Engine *engine.Engine
}

// Open creates a Service over one engine. cacheDir is the model cache root; an
// empty value leaves the engine's own model lookup in place. A negative workers
// count is mapped to zero so the engine applies its own default; model downloads
// are never allowed because the host supplies the models.
func Open(cacheDir string, workers int) (*Service, error) {
	if workers < 0 {
		workers = 0
	}
	e, err := engine.Open(engine.Options{
		CacheDir:      cacheDir,
		Workers:       workers,
		AllowDownload: false,
	})
	if err != nil {
		return nil, err
	}
	return &Service{Engine: e}, nil
}

// Close releases the engine and every model it has loaded.
func (s *Service) Close() error {
	return s.Engine.Close()
}

// KB builds one engine KB from host-owned paths. An empty index path lets the
// engine use its default <root>/.kbvec location.
func (s *Service) KB(id, root, index string) engine.KB {
	return engine.KB{ID: id, Root: root, IndexPath: index}
}
