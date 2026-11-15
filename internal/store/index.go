// Package store: RAG vector index (D1) — the material graph and chatbot share one index layer.
// Retrieval is RBAC-constrained (D4): chunks record allowed_roles; an empty array means visible to everyone.
// Vectors live in the sqlite-vec virtual table vec_chunks_vec; GORM manages only the chunk primary table.
package store

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gorm.io/gorm"
	"sentia/internal/model"
)

// ChunkSource is the text source of a material to be indexed.
type ChunkSource struct {
	EntityType   string // feature / api / repo / database / spec / testcase / release / requirement / redis_key
	EntityID     int64
	Title        string
	Text         string
	AllowedRoles []string // empty = visible to everyone
}

// VersionedEmbedder is an optional Embedder capability: the embedder can identify its own
// generation. Hash vectors (local-v1) and neural vectors (rembed:*) are physically the same 384
// dimensions but live in separate retrieval domains, and the version string is the domain key.
// store deliberately does not import internal/embed (embed imports store); the capability is
// discovered by type assertion instead.
type VersionedEmbedder interface {
	Embedder
	Version() string
}

// embedderVersion returns the retrieval domain of emb: a VersionedEmbedder reports its own version
// (an empty one falls back — the migration relies on embedder_ver never being ''); anything else,
// including a nil embedder (OpenPlain) and the pre-versioning local embedder, is the local-v1 domain.
func embedderVersion(emb Embedder) string {
	if v, ok := emb.(VersionedEmbedder); ok && v.Version() != "" {
		return v.Version()
	}
	return LocalEmbedderVersion
}

// domainFilter builds the vec_chunks domain predicate injected into every search JOIN (phase-2
// domain isolation: vectors from different embedder generations never mix in retrieval). Extracted
// as a pure constructor so tests can assert the SQL itself — vec0 is unavailable in test binaries.
// The version is embedder-defined (never user input); single quotes are stripped anyway so a
// malformed value cannot break out of the literal.
func domainFilter(ver string) string {
	return "c.embedder_ver = '" + strings.ReplaceAll(ver, "'", "") + "'"
}

func splitChunks(text string, size int) []string {
	runes := []rune(text)
	if len(runes) <= size {
		if len(runes) == 0 {
			return nil
		}
		return []string{string(runes)}
	}
	out := []string{}
	for i := 0; i < len(runes); i += size {
		end := i + size
		if end > len(runes) {
			end = len(runes)
		}
		out = append(out, string(runes[i:end]))
	}
	return out
}

// IndexEntity rebuilds a material's vector chunks in the active embedder's domain (delete-then-insert
// is scoped to that domain: chunks written by another generation stay put for their own retrieval and
// the phase-2 re-embed backfill migrates them).
// Skips vector indexing when no Embedder is injected (a database built via OpenPlain, e.g. cross-package tests).
func (s *Store) IndexEntity(src ChunkSource) error {
	// One snapshot for the whole operation: the embedder is swappable at
	// runtime (D9), so the version stamp and every vector must come from the
	// same generation even if a swap lands mid-index.
	emb := s.Embedder()
	if emb == nil {
		return nil
	}
	ver := embedderVersion(emb)
	roles := "[]"
	if len(src.AllowedRoles) > 0 {
		b, _ := json.Marshal(src.AllowedRoles)
		roles = string(b)
	}
	chunks := splitChunks(src.Text, 600)
	if len(chunks) == 0 && src.Title != "" {
		chunks = []string{src.Title}
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var ids []int64
		tx.Table("vec_chunks").Where("entity_type = ? AND entity_id = ? AND embedder_ver = ?", src.EntityType, src.EntityID, ver).
			Pluck("id", &ids)
		if len(ids) > 0 {
			tx.Exec(`DELETE FROM vec_chunks_vec WHERE rowid IN ?`, ids)
		}
		tx.Where("entity_type = ? AND entity_id = ? AND embedder_ver = ?", src.EntityType, src.EntityID, ver).Delete(&model.VecChunk{})
		for _, ch := range chunks {
			vec, err := emb.Embed(src.Title + "\n" + ch)
			if err != nil {
				return err
			}
			blob, err := vecSerialize(vec)
			if err != nil {
				return err
			}
			chunk := model.VecChunk{
				EntityType: src.EntityType, EntityID: src.EntityID,
				Title: src.Title, ChunkText: ch, AllowedRoles: roles, EmbedderVer: ver, CreatedAt: Now(),
			}
			if err := tx.Create(&chunk).Error; err != nil {
				return err
			}
			if err := tx.Exec(`INSERT INTO vec_chunks_vec(rowid, embedding) VALUES(?,?)`, chunk.ID, blob).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// RemoveIndex deletes a material's index.
func (s *Store) RemoveIndex(entityType string, entityID int64) error {
	var ids []int64
	s.db.Table("vec_chunks").Where("entity_type = ? AND entity_id = ?", entityType, entityID).
		Pluck("id", &ids)
	if len(ids) > 0 {
		s.db.Exec(`DELETE FROM vec_chunks_vec WHERE rowid IN ?`, ids)
	}
	return s.db.Where("entity_type = ? AND entity_id = ?", entityType, entityID).Delete(&model.VecChunk{}).Error
}

// SearchChunk is a permission-filtered search result (D4).
type SearchChunk struct {
	EntityType string  `json:"entity_type"`
	EntityID   int64   `json:"entity_id"`
	Title      string  `json:"title"`
	Text       string  `json:"text"`
	Score      float64 `json:"score"`
}

// Search performs vector retrieval, filtering allowed_roles: an empty list is visible to all; otherwise the user's groups must intersect.
// boostTypes: per D2, group-scoped retrieval is boosted — matching material types get a score lift, then re-rank.
// Message vectors with entity_type = 'chat' never enter material retrieval (in-session memory only).
func (s *Store) Search(query string, userGroups []string, boostTypes []string, k int) ([]SearchChunk, error) {
	if k <= 0 {
		k = 8
	}
	// Snapshot embedder + domain together: the query vector and the domain
	// filter must agree even if a runtime swap lands between them.
	emb := s.Embedder()
	ver := embedderVersion(emb)
	qv, err := emb.Embed(query)
	if err != nil {
		return nil, err
	}
	blob, err := vecSerialize(qv)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Raw(`SELECT c.id, c.entity_type, c.entity_id, c.title, c.chunk_text, c.allowed_roles, v.distance
	  FROM vec_chunks_vec v JOIN vec_chunks c ON c.id = v.rowid
	  WHERE v.embedding MATCH ? AND k = ? AND c.entity_type != 'chat' AND `+domainFilter(ver)+`
	  ORDER BY v.distance`, blob, k*4).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type scored struct {
		sc SearchChunk
	}
	out := []scored{}
	for rows.Next() {
		var id int64
		var sc SearchChunk
		var rolesRaw string
		var dist float64
		if err := rows.Scan(&id, &sc.EntityType, &sc.EntityID, &sc.Title, &sc.Text, &rolesRaw, &dist); err != nil {
			return nil, err
		}
		var roles []string
		_ = json.Unmarshal([]byte(rolesRaw), &roles)
		if len(roles) > 0 && !intersect(roles, userGroups) {
			continue
		}
		sc.Score = 1 / (1 + dist)
		for _, bt := range boostTypes {
			if sc.EntityType == bt {
				sc.Score *= 1.25 // D2 retrieval emphasis boost
			}
		}
		out = append(out, scored{sc})
		if len(out) >= k*2 {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].sc.Score > out[j].sc.Score })
	chunks := []SearchChunk{}
	for i := 0; i < len(out) && i < k; i++ {
		chunks = append(chunks, out[i].sc)
	}
	return chunks, nil
}

// SearchInSession searches within a conversation's message vectors (D5 memory layer: message text / vector / summary three-tier storage).
func (s *Store) SearchInSession(sessionID int64, query string, k int) ([]SearchChunk, error) {
	if k <= 0 {
		k = 3
	}
	// Snapshot embedder + domain together (Search precedent).
	emb := s.Embedder()
	ver := embedderVersion(emb)
	qv, err := emb.Embed(query)
	if err != nil {
		return nil, err
	}
	blob, err := vecSerialize(qv)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Raw(`SELECT c.id, c.entity_id, c.title, c.chunk_text, v.distance
	  FROM vec_chunks_vec v JOIN vec_chunks c ON c.id = v.rowid
	  WHERE v.embedding MATCH ? AND k = ? AND c.entity_type = 'chat' AND `+domainFilter(ver)+`
	    AND c.entity_id IN (SELECT id FROM chat_messages WHERE session_id = ?)
	  ORDER BY v.distance`, blob, k*2, sessionID).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SearchChunk{}
	for rows.Next() {
		var id, msgID int64
		var sc SearchChunk
		var dist float64
		if err := rows.Scan(&id, &msgID, &sc.Title, &sc.Text, &dist); err != nil {
			return nil, err
		}
		sc.EntityType = "chat"
		sc.EntityID = msgID
		sc.Score = 1 / (1 + dist)
		out = append(out, sc)
		if len(out) >= k {
			break
		}
	}
	return out, rows.Err()
}

// IndexChatMessage writes a conversation message into the vector layer (D5).
func (s *Store) IndexChatMessage(msgID int64, content string) {
	if strings.TrimSpace(content) == "" {
		return
	}
	// Snapshot embedder + domain together (Search precedent).
	emb := s.Embedder()
	ver := embedderVersion(emb)
	vec, err := emb.Embed(content)
	if err != nil {
		return
	}
	blob, err := vecSerialize(vec)
	if err != nil {
		return
	}
	// Stamped with the active domain: SearchInSession filters on it, so an unstamped chat chunk
	// (embedder_ver = '') would be invisible to in-session memory retrieval.
	chunk := model.VecChunk{EntityType: "chat", EntityID: msgID, Title: "会话消息", ChunkText: content, AllowedRoles: "[]", EmbedderVer: ver, CreatedAt: Now()}
	if err := s.db.Create(&chunk).Error; err != nil {
		return
	}
	_ = s.db.Exec(`INSERT INTO vec_chunks_vec(rowid, embedding) VALUES(?,?)`, chunk.ID, blob).Error
}

// PruneChatChunks prunes message vectors outside the compaction window.
func (s *Store) PruneChatChunks(sessionID int64, beforeID int64) {
	var ids []int64
	s.db.Table("vec_chunks").Where("entity_type = 'chat' AND entity_id IN (?)",
		s.db.Table("chat_messages").Select("id").Where("session_id = ? AND id < ?", sessionID, beforeID)).
		Pluck("id", &ids)
	if len(ids) > 0 {
		s.db.Exec(`DELETE FROM vec_chunks_vec WHERE rowid IN ?`, ids)
		s.db.Where("entity_type = 'chat' AND id IN ?", ids).Delete(&model.VecChunk{})
	}
}

func intersect(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

// ReindexAll rebuilds the full index (collect walks all materials and calls emit).
func (s *Store) ReindexAll(collect func(emit func(ChunkSource) error) error) error {
	if err := s.db.Exec(`DELETE FROM vec_chunks_vec`).Error; err != nil {
		return fmt.Errorf("clear vector table: %w", err)
	}
	if err := s.db.Exec(`DELETE FROM vec_chunks`).Error; err != nil {
		return err
	}
	return collect(s.IndexEntity)
}

// CountDomainChunks reports how many material chunks one retrieval domain holds (chat message
// vectors excluded — the same scope ReindexDomain migrates). The startup assembly gates the
// copy-based rebuild on it: an empty target domain means the rebuild has not run yet, and an
// empty source domain means there is nothing to migrate.
func (s *Store) CountDomainChunks(ver string) int64 {
	var n int64
	if err := s.db.Raw(`SELECT COUNT(*) FROM vec_chunks WHERE embedder_ver = ? AND entity_type <> 'chat'`, ver).
		Scan(&n).Error; err != nil {
		return 0
	}
	return n
}

// domainChunk is one candidate row of a copy-based domain rebuild: the original embed input
// (Title + ChunkText) plus the metadata needed to re-create the row verbatim in the target domain.
type domainChunk struct {
	ID           int64
	EntityType   string
	EntityID     int64
	Title        string
	ChunkText    string
	AllowedRoles string
}

// collectDomainChunks selects every material chunk of one retrieval domain (copy-based rebuild,
// step 1). Chat message vectors are skipped — they belong to in-session memory, not the material
// index. Reads touch only the plain vec_chunks table (no vec0), so this half is unit-testable on
// OpenPlain databases.
func (s *Store) collectDomainChunks(from string) ([]domainChunk, error) {
	var out []domainChunk
	if err := s.db.Raw(`SELECT id, entity_type, entity_id, title, chunk_text, allowed_roles
	  FROM vec_chunks WHERE embedder_ver = ? AND entity_type <> 'chat' ORDER BY id`, from).
		Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("collect %s domain chunks: %w", from, err)
	}
	return out, nil
}

// ReindexDomain copies every material chunk of the `from` retrieval domain into the `to` domain,
// re-embedding the original input string (Title + "\n" + ChunkText — the exact string IndexEntity
// embedded) so the copy is byte-for-byte equivalent to an incremental index of the same source.
// From-domain rows stay put (copy-based switch): both domains keep serving until the caller
// retires the old one. All inserts run in one transaction — any failure rolls the whole copy
// back, leaving the to domain without half-written rows. Called by the startup assembly when the
// configured provider's domain differs from the one on disk.
func (s *Store) ReindexDomain(from, to string) error {
	emb := s.Embedder()
	if emb == nil {
		return fmt.Errorf("reindex %s -> %s: no embedder injected", from, to)
	}
	if from == to {
		return fmt.Errorf("reindex: source and target domain are both %q", from)
	}
	chunks, err := s.collectDomainChunks(from)
	if err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, ch := range chunks {
			vec, err := emb.Embed(ch.Title + "\n" + ch.ChunkText)
			if err != nil {
				return fmt.Errorf("embed %s/%d chunk: %w", ch.EntityType, ch.EntityID, err)
			}
			blob, err := vecSerialize(vec)
			if err != nil {
				return fmt.Errorf("serialize %s/%d vector: %w", ch.EntityType, ch.EntityID, err)
			}
			row := model.VecChunk{
				EntityType: ch.EntityType, EntityID: ch.EntityID,
				Title: ch.Title, ChunkText: ch.ChunkText, AllowedRoles: ch.AllowedRoles,
				EmbedderVer: to, CreatedAt: Now(),
			}
			if err := tx.Create(&row).Error; err != nil {
				return fmt.Errorf("copy %s/%d chunk row: %w", ch.EntityType, ch.EntityID, err)
			}
			if err := tx.Exec(`INSERT INTO vec_chunks_vec(rowid, embedding) VALUES(?,?)`, row.ID, blob).Error; err != nil {
				return fmt.Errorf("copy %s/%d vector row: %w", ch.EntityType, ch.EntityID, err)
			}
		}
		return nil
	})
}
