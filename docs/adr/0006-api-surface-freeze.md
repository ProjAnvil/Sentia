# ADR 0006: API surface freeze — success shapes, error envelope, request correlation

- Status: Accepted
- Date: 2026-11-17
- Related: error-code system spec (`docs/specs/2026-11-12-error-code-system-spec.md`), design-auto-perception spec §4.2 (202 poll slot, 2026-11-15), list pagination (`internal/server/list_page_test.go`), API-surface review P0

## Context

The REST surface grew shape-by-shape across specs: some collections return bare
JSON arrays, newer ones return a pagination envelope, writes return `{"ok":true}`,
and async dispatches return `202` plus a poll slot. The error side already has a
registry of SCREAMING_SNAKE codes (ADR-tagged spec above), but the transport
mapping had holes — Fiber's router-level 405 (`ErrMethodNotAllowed`) and the
body-limit 413 both decoded to `INTERNAL_ERROR`, producing contradictory
responses such as `HTTP 405` with `code=INTERNAL_ERROR`. Nothing correlated a
client-reported failure to a server log line: responses carried no request id.

This ADR freezes what exists, closes the two decode holes, and adds the
correlation id, so clients and the SPA can rely on a closed set of shapes.

## Decision

### 1. Success shapes — exactly five, frozen

1. **Bare resource** — a single JSON object (e.g. `GET /api/auth/me` user
   payload, `GET /api/projects/:id`).
2. **Bare array** — a top-level JSON array. Legacy collections only
   (`GET /api/repos`, `/api/projects`, ...); see rule in §3.
3. **Write confirmation** — `{"ok":true}` (optionally with extra keys such as
   the affected id), the response for synchronous mutations that return no
   resource body.
4. **Pagination envelope** — `{"items":[...],"total":<int>,"page":<int>,"size":<int>}`
   (e.g. `GET /api/defects`, `GET /api/features` with any of the
   `page`/`size`/`q`/`status` switches).
5. **202 + poll slot** — async dispatch answers `202` with a handle body
   (e.g. `{"batch_id":...,"accepted":...,"skipped":...}` from
   `POST /api/perceive-batch`) plus a GET endpoint that reports progress and
   the terminal state.

### 2. Error shape — `{"code","error","request_id"}` with the SNAKE registry

Every error response is the dual-layer form: the HTTP status carries the
transport semantics, the body carries the machine-readable registry code
(SCREAMING_SNAKE, `internal/errcode`) plus the English message:

```json
{"code":"METHOD_NOT_ALLOWED","error":"Method Not Allowed","request_id":"a1b2c3d4"}
```

`errcode.Respond` remains the single error exit. The Fiber status-to-code
mapping is now complete for the generic transport statuses: 401
`AUTH_UNAUTHENTICATED`, 403 `PERM_DENIED`, 404 `NOT_FOUND`, **405
`METHOD_NOT_ALLOWED`**, **413 `PAYLOAD_TOO_LARGE`** (new codes; 413 for the
request body limit — domain file-size 413 stays `REPO_FILE_TOO_LARGE`);
everything unmapped remains `INTERNAL_ERROR` at 500. `request_id` rides every
error body that has a correlation id (§4); bare test contexts without the
middleware simply omit the field.

### 3. New collection endpoints are envelope-only

No NEW collection (list) endpoint may return a bare array (shape 2). New
collections return the pagination envelope (shape 4) — even when unpaginated
in v1 (`total`/`page`/`size` still present, `items` carries the rows). Legacy
bare-array endpoints keep their shape for compatibility and migrate only via
an explicit, separately-reviewed change.

### 4. `X-Request-Id` on all responses

A server-side middleware generates a fresh 8-hex-char id per request, echoes
it on the `X-Request-Id` response header of every response — success, coded
error, router error (404/405), SPA fallback — and stashes it in Fiber Locals.
`errcode.Respond` folds the same value into the error body (`request_id`)
and into its structured `logx` line, so a reported id joins a client report
to the exact server log entry. The id is always generated server-side; an
inbound `X-Request-Id` header is never trusted (spoofing / log-injection).
Success bodies are unchanged — correlation for them is header-only.

## Consequences

- Clients (SPA `errText` chain, e2e suites) can keep reading `error`/`code`;
  the added `request_id` field is additive and ignored by existing consumers.
- The SPA i18n tables gain `err.METHOD_NOT_ALLOWED` /
  `err.PAYLOAD_TOO_LARGE` (both locales), keeping the err.* key parity test
  and the registry-count drift checks aligned at 73 codes.
- API reviewers now reject any new bare-array list endpoint at review time;
  the envelope shape is the default for new collections.
- `errcode` imports `logx` (sole exception to its no-sibling-import rule):
  `logx` is a stdlib-only logging leaf, so the dependency stays one-way and
  the protocol package remains free of domain imports.
- Wrong-method requests against `/api/*` now read `405
  {"code":"METHOD_NOT_ALLOWED"}` in every context where the router (not an
  auth middleware) answers; wrong-credential paths are unchanged.
