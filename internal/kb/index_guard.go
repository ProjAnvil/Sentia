package kb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ProjAnvil/kbcli/engine"
)

// IndexValidator is the optional capability a KB service exposes so the add
// endpoint can refuse a directory whose existing index cannot be used. The
// engine contract already reports incompatible and unreadable indexes through
// Status; no remote change is needed.
type IndexValidator interface {
	ValidateNewBaseIndex(ctx context.Context, projectID int64, root, indexPath string) error
}

var _ IndexValidator = (*Service)(nil)

// statusEngine is the slice of EngineAPI used by the guard. The search-only
// seam does not have to implement it.
type statusEngine interface {
	Status(context.Context, []engine.KB, engine.StatusRequest) ([]engine.KBStatus, error)
}

// ValidateNewBaseIndex checks a directory that already carries an index before
// the host inserts a base row. A missing index is fine: the engine will create
// it on the first build. An existing but unwritable or incompatible index is
// rejected without writing anything, so a later build cannot silently replace
// a foreign or read-only file.
func (s *Service) ValidateNewBaseIndex(ctx context.Context, projectID int64, root, indexPath string) error {
	if indexPath == "" {
		indexPath = filepath.Join(root, ".kbvec")
	}
	if err := CheckIndexWritable(indexPath); err != nil {
		return err
	}
	eng, ok := s.engine.(statusEngine)
	if !ok {
		return errors.New("KB engine cannot check index status")
	}
	indexOpts, _, issues, err := OptionsForProject(s.st, projectID)
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		return errors.New("invalid KB settings: " + issues[0].Field)
	}
	states, err := eng.Status(ctx, []engine.KB{{
		ID: "new-base", Root: root, IndexPath: indexPath,
	}}, engine.StatusRequest{
		Profile:    indexOpts.Profile,
		Embedder:   indexOpts.Embedder,
		EmbedModel: indexOpts.EmbedModel,
		Ingest:     indexOpts.Ingest,
	})
	if err != nil {
		return err
	}
	if len(states) == 0 {
		return errors.New("KB engine returned no index status")
	}
	switch states[0].State {
	case engine.KBIncompatible, engine.KBFailed:
		return fmt.Errorf("existing KB index cannot be used: %s", states[0].State)
	}
	return nil
}

// CheckIndexWritable is a non-destructive write probe: it never opens the
// file for writing data and never truncates it. Mode bits are checked as well
// so a read-only file is rejected even when the process runs as root.
func CheckIndexWritable(indexPath string) error {
	info, err := os.Stat(indexPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect KB index %s: %w", indexPath, err)
	}
	if info.IsDir() {
		return fmt.Errorf("KB index path is a directory: %s", indexPath)
	}
	if info.Mode().Perm()&0o222 == 0 {
		return fmt.Errorf("existing KB index is not writable: %s", indexPath)
	}
	f, err := os.OpenFile(indexPath, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("existing KB index is not writable: %w", err)
	}
	return f.Close()
}
