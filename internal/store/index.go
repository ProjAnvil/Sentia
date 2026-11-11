// Package store: RAG 向量索引（D1）——物料图谱与 chatbot 共用同一索引层。
// 检索受 RBAC 约束（D4）：chunk 记录 allowed_roles，空数组表示全员可见。
// 向量存 sqlite-vec 虚表 vec_chunks_vec，GORM 只管 chunk 主表。
package store

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gorm.io/gorm"
	"sentia/internal/model"
)

// ChunkSource 是待索引物料的文本来源。
type ChunkSource struct {
	EntityType   string   // feature / api / repo / database / spec / testcase / release / requirement / redis_key
	EntityID     int64
	Title        string
	Text         string
	AllowedRoles []string // 空 = 全员可见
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

// IndexEntity 重建某物料的向量 chunk（先删后插）。
// Embedder 未注入（OpenPlain 构造的库，如跨包测试）时跳过向量索引。
func (s *Store) IndexEntity(src ChunkSource) error {
	if s.Emb == nil {
		return nil
	}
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
		tx.Table("vec_chunks").Where("entity_type = ? AND entity_id = ?", src.EntityType, src.EntityID).
			Pluck("id", &ids)
		if len(ids) > 0 {
			tx.Exec(`DELETE FROM vec_chunks_vec WHERE rowid IN ?`, ids)
		}
		tx.Where("entity_type = ? AND entity_id = ?", src.EntityType, src.EntityID).Delete(&model.VecChunk{})
		for _, ch := range chunks {
			vec, err := s.Emb.Embed(src.Title + "\n" + ch)
			if err != nil {
				return err
			}
			blob, err := vecSerialize(vec)
			if err != nil {
				return err
			}
			chunk := model.VecChunk{
				EntityType: src.EntityType, EntityID: src.EntityID,
				Title: src.Title, ChunkText: ch, AllowedRoles: roles, CreatedAt: Now(),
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

// RemoveIndex 删除物料索引。
func (s *Store) RemoveIndex(entityType string, entityID int64) error {
	var ids []int64
	s.db.Table("vec_chunks").Where("entity_type = ? AND entity_id = ?", entityType, entityID).
		Pluck("id", &ids)
	if len(ids) > 0 {
		s.db.Exec(`DELETE FROM vec_chunks_vec WHERE rowid IN ?`, ids)
	}
	return s.db.Where("entity_type = ? AND entity_id = ?", entityType, entityID).Delete(&model.VecChunk{}).Error
}

// SearchChunk 是带权限过滤的检索结果（D4）。
type SearchChunk struct {
	EntityType string  `json:"entity_type"`
	EntityID   int64   `json:"entity_id"`
	Title      string  `json:"title"`
	Text       string  `json:"text"`
	Score      float64 `json:"score"`
}

// Search 向量检索，过滤 allowed_roles：空列表全员可见；否则需与用户组有交集。
// boostTypes 命中 D2 按组检索加权：对应物料类型得分提升后重排。
// entity_type = 'chat' 的消息向量不进入物料检索（仅会话内记忆用）。
func (s *Store) Search(query string, userGroups []string, boostTypes []string, k int) ([]SearchChunk, error) {
	if k <= 0 {
		k = 8
	}
	qv, err := s.Emb.Embed(query)
	if err != nil {
		return nil, err
	}
	blob, err := vecSerialize(qv)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Raw(`SELECT c.id, c.entity_type, c.entity_id, c.title, c.chunk_text, c.allowed_roles, v.distance
	  FROM vec_chunks_vec v JOIN vec_chunks c ON c.id = v.rowid
	  WHERE v.embedding MATCH ? AND k = ? AND c.entity_type != 'chat'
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
				sc.Score *= 1.25 // D2 检索侧重加权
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

// SearchInSession 在会话消息向量中检索（D5 记忆层：消息原文 / 向量 / 摘要三层存储）。
func (s *Store) SearchInSession(sessionID int64, query string, k int) ([]SearchChunk, error) {
	if k <= 0 {
		k = 3
	}
	qv, err := s.Emb.Embed(query)
	if err != nil {
		return nil, err
	}
	blob, err := vecSerialize(qv)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Raw(`SELECT c.id, c.entity_id, c.title, c.chunk_text, v.distance
	  FROM vec_chunks_vec v JOIN vec_chunks c ON c.id = v.rowid
	  WHERE v.embedding MATCH ? AND k = ? AND c.entity_type = 'chat'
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

// IndexChatMessage 把会话消息写入向量层（D5）。
func (s *Store) IndexChatMessage(msgID int64, content string) {
	if strings.TrimSpace(content) == "" {
		return
	}
	vec, err := s.Emb.Embed(content)
	if err != nil {
		return
	}
	blob, err := vecSerialize(vec)
	if err != nil {
		return
	}
	chunk := model.VecChunk{EntityType: "chat", EntityID: msgID, Title: "会话消息", ChunkText: content, AllowedRoles: "[]", CreatedAt: Now()}
	if err := s.db.Create(&chunk).Error; err != nil {
		return
	}
	_ = s.db.Exec(`INSERT INTO vec_chunks_vec(rowid, embedding) VALUES(?,?)`, chunk.ID, blob).Error
}

// PruneChatChunks 清理压缩窗口之外的消息向量。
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

// ReindexAll 重建全量索引（collect 遍历所有物料并调用 emit）。
func (s *Store) ReindexAll(collect func(emit func(ChunkSource) error) error) error {
	if err := s.db.Exec(`DELETE FROM vec_chunks_vec`).Error; err != nil {
		return fmt.Errorf("clear vector table: %w", err)
	}
	if err := s.db.Exec(`DELETE FROM vec_chunks`).Error; err != nil {
		return err
	}
	return collect(s.IndexEntity)
}
