// keylookup.go: human-key lookups for the agent tool layer (agent-tools spec 2026-11-21)
// — the chat agent addresses entities by their P/F/BR/… keys, and tools resolve them
// to rows with the same semantics the URL scheme uses.
package store

import (
	"errors"

	"sentia/internal/model"
)

var ErrKeyNotFound = errors.New("key not found")

// FeatureByKey resolves F0001-style keys; ErrKeyNotFound when no row carries the key.
func (s *Store) FeatureByKey(key string) (*model.Feature, error) {
	var f model.Feature
	if err := s.db.Where("key = ?", key).Limit(1).First(&f).Error; err != nil || f.ID == 0 {
		return nil, ErrKeyNotFound
	}
	return &f, nil
}

// ProjectByKey resolves P0001-style keys.
func (s *Store) ProjectByKey(key string) (*model.Project, error) {
	var p model.Project
	if err := s.db.Where("key = ?", key).Limit(1).First(&p).Error; err != nil || p.ID == 0 {
		return nil, ErrKeyNotFound
	}
	return &p, nil
}

// GetProject fetches a project row by id.
func (s *Store) GetProject(id int64) (*model.Project, error) {
	var p model.Project
	if err := s.db.First(&p, id).Error; err != nil || p.ID == 0 {
		return nil, ErrKeyNotFound
	}
	return &p, nil
}

// ProjectOfFeature returns the feature's project id (0 when the feature is missing).
func (s *Store) ProjectOfFeature(featureID int64) int64 {
	f, err := s.GetFeature(featureID)
	if err != nil {
		return 0
	}
	return f.ProjectID
}
