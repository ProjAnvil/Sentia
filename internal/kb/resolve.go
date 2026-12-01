package kb

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/model"
	"sentia/internal/store"
)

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

// indexPathFor uses the index row's root as the index location. Sentia's
// default is one .kbvec inside the knowledge-base directory; a row whose root
// differs from the base root still yields exactly one file per directory.
func indexPathFor(root string, index model.KBIndex) string {
	if index.RootPath != "" {
		return filepath.Join(index.RootPath, ".kbvec")
	}
	return filepath.Join(root, ".kbvec")
}
