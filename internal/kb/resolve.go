package kb

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/model"
	"sentia/internal/store"
)

// ensureDocsRoot creates the system-owned docs directory on first use. The
// docs KB is virtual until feature rows are materialized into it, so a fresh
// data dir has no folder. The engine rejects a missing root before it reads
// any other KB in the request, which also blocks status and sync for bases
// the user added. Creating it here keeps every engine path valid.
func ensureDocsRoot(root string) error {
	return os.MkdirAll(root, 0o755)
}

// KBsForProject builds the engine input for one project: the registered docs
// KB first, then every directory the project added, in id order. Each KB owns
// one index file; two bases sharing a directory resolve to the same index.
// Overlapping roots and duplicate ids are left to the engine's own KB
// validation, which is the single authority for rejecting them.
func KBsForProject(st *store.Store, root func(string) string, projectID int64) ([]engine.KB, error) {
	var project model.Project
	if err := st.DB().Select("key").Where("id = ?", projectID).First(&project).Error; err != nil {
		return nil, err
	}
	projectKey := project.Key
	if projectKey == "" {
		projectKey = fmt.Sprintf("P%04d", projectID)
	}
	docsRoot := filepath.Join(root(projectKey), "docs")
	if err := ensureDocsRoot(docsRoot); err != nil {
		return nil, err
	}
	docsIndex, err := st.GetOrCreateKBIndex(docsRoot, projectID, "docs")
	if err != nil {
		return nil, err
	}

	kbs := []engine.KB{{
		ID:        "docs",
		Root:      docsRoot,
		IndexPath: indexPathFor(docsRoot, docsIndex),
	}}
	bases, err := st.ListProjectKBBases(projectID)
	if err != nil {
		return nil, err
	}
	for _, base := range bases {
		var index model.KBIndex
		if err := st.DB().Where("id = ?", base.IndexID).First(&index).Error; err != nil {
			return nil, err
		}
		kbs = append(kbs, engine.KB{
			ID:        "base-" + strconv.FormatInt(base.ID, 10),
			Root:      index.RootPath,
			IndexPath: indexPathFor(index.RootPath, index),
		})
	}
	return kbs, nil
}

// ResolveKBForProject resolves an addressable KB id within one project.
// Positive ids are KBBase rows; negative ids are docs index rows, addressed by
// -id so a docs pseudo-base can never collide with a real base. Both lookups
// are scoped to projectID: another project's id reads as not found.
func ResolveKBForProject(st *store.Store, projectID, id int64) (engine.KB, model.KBIndex, error) {
	if projectID <= 0 || id == 0 || id == math.MinInt64 {
		return engine.KB{}, model.KBIndex{}, errors.New("project_id and kb_id must identify one project KB")
	}
	if id > 0 {
		var base model.KBBase
		if err := st.DB().Where("project_id = ? AND id = ?", projectID, id).First(&base).Error; err != nil {
			return engine.KB{}, model.KBIndex{}, err
		}
		var index model.KBIndex
		if err := st.DB().Where("id = ?", base.IndexID).First(&index).Error; err != nil {
			return engine.KB{}, model.KBIndex{}, err
		}
		return engine.KB{
			ID:        "base-" + strconv.FormatInt(base.ID, 10),
			Root:      index.RootPath,
			IndexPath: indexPathFor(index.RootPath, index),
		}, index, nil
	}
	var index model.KBIndex
	if err := st.DB().Where("id = ? AND kind = ? AND root_project_id = ?", -id, "docs", projectID).First(&index).Error; err != nil {
		return engine.KB{}, model.KBIndex{}, err
	}
	if err := ensureDocsRoot(index.RootPath); err != nil {
		return engine.KB{}, model.KBIndex{}, err
	}
	return engine.KB{
		ID:        "docs",
		Root:      index.RootPath,
		IndexPath: indexPathFor(index.RootPath, index),
	}, index, nil
}

// indexPathFor uses the index row's root as the index location. Sentia's
// default is one .kbvec inside the knowledge-base directory; a row whose root
// differs from the base root still yields exactly one file per directory.
func indexPathFor(root string, index model.KBIndex) string {
	if index.RootPath != "" {
		return filepath.Join(index.RootPath, ".kbvec")
	}
	return filepath.Join(root, ".kbvec")
}
