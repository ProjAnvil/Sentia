// Doc-comment api (ruling #3, 2026-11-20): forum-style threads on feature/spec/plan
// details. Same interaction contract as the defect-comment endpoints (defects.ts):
// envelope-wrapped JSON, multipart create with files[], author-or-admin edit, and
// whitelist-served attachments fetched as authed blobs. :type maps the entity —
// feature → feature id, spec/plan → system-requirement id (spec and plan keep
// DISTINCT threads on the same system requirement).
import { api } from './http'

export type CommentEntityType = 'feature' | 'spec' | 'plan'

export interface CommentAttachment {
  name: string // original file name
  file: string // stored name (GET /comment-files/:name)
}

export interface DocComment {
  id: number
  entity_type: string
  entity_id: number
  author_id: number
  author: string
  body: string
  attachments: string // JSON [{name,file}]
  edited: boolean
  created_at: string
  updated_at: string
}

// Parse the attachments JSON column; malformed rows degrade to no attachments.
export function parseCommentAttachments(c: DocComment): CommentAttachment[] {
  try { return JSON.parse(c.attachments || '[]') } catch { return [] }
}

export const listComments = (type: CommentEntityType, id: number) =>
  api.get<DocComment[]>(`/comments/${type}/${id}`, { _silent: true })

// Multipart post (postDefectComment precedent): form field `body` + files[0..n].
export const postComment = (type: CommentEntityType, id: number, body: string, files: File[]) => {
  const form = new FormData()
  form.append('body', body)
  files.forEach((f, i) => form.append(`files[${i}]`, f))
  return api.post(`/comments/${type}/${id}`, form, { _silent: true, headers: { 'Content-Type': 'multipart/form-data' } })
}

// Author-or-admin edit (backend keys authorization by author_id); flips the edited flag.
export const editComment = (cid: number, body: string) =>
  api.put(`/comments/${cid}`, { body })

// Authed binary fetch (defect-attachment precedent): callers build object URLs and
// own their revoke lifecycle.
export const fetchCommentFile = (name: string) =>
  api.get(`/comment-files/${name}`, { _silent: true, responseType: 'blob' })
