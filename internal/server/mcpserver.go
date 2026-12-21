// mcpserver.go: embedded MCP server (Task 2, mark3labs/mcp-go) — externally served at /mcp
// via the StreamableHTTP surface (Bearer auth reuses authMiddleware; an unauthorized 401 precedes any
// MCP protocol handling); internally the Task 9 perception agent reuses the same instance in-process (buildMCPServer
// is idempotent). Four read-only tools: file listing / windowed file read / KB query / context overview;
// Task 9 adds design-draft upsert / draft listing; versioning adds list_versions / create_version;
// every tools/call records one action=mcp.tool audit entry.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"

	"sentia/internal/agenttools"
	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/sense"
	"sentia/internal/store"
)

// Read-tool line-window constraints (brief: default 500, cap 2000 — sense.ReadRepoFile
// itself is uncapped; the clamping happens only here).
const (
	mcpReadDefaultLimit = 500
	mcpReadMaxLimit     = 2000
)

// mcpRequireRepoID parses the repo_id argument (mcp RequireInt returns int; the store side uses int64).
func mcpRequireRepoID(req mcp.CallToolRequest) (int64, error) {
	v, err := req.RequireInt("repo_id")
	if err != nil {
		return 0, err
	}
	return int64(v), nil
}

// buildMCPServer builds the MCP server registering the four read-only tools. Idempotent: the instance is cached on
// the Server, so repeated Handler() calls and the Task 9 in-process direct connection share one instance.
func (s *Server) buildMCPServer() *mcpserver.MCPServer {
	if s.mcpSrv != nil {
		return s.mcpSrv
	}
	srv := mcpserver.NewMCPServer("sentia", "0.1.0")

	srv.AddTool(mcp.NewTool("sentia_repo_list_files",
		mcp.WithDescription("列出代码库已索引的文件清单（路径/大小/语言）"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithNumber("repo_id", mcp.Required(), mcp.Description("repo ID")),
	), s.mcpListFiles)

	srv.AddTool(mcp.NewTool("sentia_repo_read_file",
		mcp.WithDescription("读取代码库内一个文本文件（行窗口：offset 0 基行号，limit 缺省 500、上限 2000）"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithNumber("repo_id", mcp.Required(), mcp.Description("repo ID")),
		mcp.WithString("path", mcp.Required(), mcp.Description("仓库内相对路径")),
		mcp.WithNumber("offset", mcp.Description("0 基起始行号，缺省 0")),
		mcp.WithNumber("limit", mcp.Description("读取行数"), mcp.DefaultNumber(mcpReadDefaultLimit)),
	), s.mcpReadFile)

	srv.AddTool(mcp.NewTool("sentia_repo_get_kb",
		mcp.WithDescription("获取代码库感知产出的知识库文档（README/SUMMARY/ARCHITECTURE/FILE_INDEX）"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithNumber("repo_id", mcp.Required(), mcp.Description("repo ID")),
		mcp.WithString("kind", mcp.Description("文档类型（README/SUMMARY/ARCHITECTURE/FILE_INDEX），缺省返回全部")),
	), s.mcpGetKB)

	srv.AddTool(mcp.NewTool("sentia_context_overview",
		mcp.WithDescription("代码库上下文总览：repo 元信息 + 语言构成 + KB 四件套内容（AI 感知的一站式入口）"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithNumber("repo_id", mcp.Required(), mcp.Description("repo ID")),
	), s.mcpContextOverview)

	// Task 9 write-side tool (also usable by external AI via the /mcp surface): draft upsert.
	srv.AddTool(mcp.NewTool("sentia_design_upsert_draft",
		mcp.WithDescription("写入/替换一类设计草稿。同键已有草稿则原位替换（replaced）；同键已确认的设计则自动创建新版本草稿（version_created）；否则新建（created）。按 kind 填对应字段：enum 需 code；database 需 name；redis_key 需 key_pattern"),
		mcp.WithString("kind", mcp.Required(), mcp.Enum("enum", "database", "redis_key"), mcp.Description("设计类型")),
		mcp.WithNumber("repo_id", mcp.Required(), mcp.Description("repo ID")),
		mcp.WithString("code", mcp.Description("enum 自然键：枚举代码名（如 OrderStatus）")),
		mcp.WithString("name", mcp.Description("名称（enum 显示名；database 自然键，如 订单库）")),
		mcp.WithString("description", mcp.Description("设计说明")),
		mcp.WithString("values_json", mcp.Description(`enum 取值 JSON 数组：[{"value":0,"label":"待支付"}]`)),
		mcp.WithString("tables_json", mcp.Description(`database 表结构 JSON：{"orders":{"cols":[{"name":"id","type":"bigint"}]}}`)),
		mcp.WithString("key_pattern", mcp.Description("redis_key 自然键：key 模式（如 order:{id}:status）")),
		mcp.WithString("ttl", mcp.Description("redis_key 过期时间（如 3600s）")),
		mcp.WithString("value_struct", mcp.Description("redis_key 值结构 JSON")),
		mcp.WithString("serialization", mcp.Description("redis_key 序列化格式（json/protobuf 等）")),
		mcp.WithString("scenario", mcp.Description("redis_key 使用场景说明")),
	), s.mcpDesignUpsertDraft)

	srv.AddTool(mcp.NewTool("sentia_design_list_drafts",
		mcp.WithDescription("列出三类设计草稿（status=draft）：enums / databases / redis_keys"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithNumber("repo_id", mcp.Description("repo ID，缺省全量")),
	), s.mcpDesignListDrafts)

	srv.AddTool(mcp.NewTool("sentia_design_list_versions",
		mcp.WithDescription("感知已有设计及其版本链：返回 design_id、版本号、状态、是否当前版本、设计名称与 repo_id。可按 repo_id 或 design_id 过滤"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithNumber("repo_id", mcp.Description("repo ID，缺省全量")),
		mcp.WithString("design_id", mcp.Description("设计 ID（DS####），缺省列出全部设计")),
	), s.mcpDesignListVersions)

	srv.AddTool(mcp.NewTool("sentia_design_create_version",
		mcp.WithDescription("为已有设计创建新版本草稿：按 kind + 自然键定位已确认设计，写入新内容并生成一条可人工确认的 draft 版本。只产草稿，不能确认"),
		mcp.WithString("kind", mcp.Required(), mcp.Enum("enum", "database", "redis_key"), mcp.Description("设计类型")),
		mcp.WithNumber("repo_id", mcp.Required(), mcp.Description("repo ID")),
		mcp.WithString("code", mcp.Description("enum 自然键：枚举代码名")),
		mcp.WithString("name", mcp.Description("名称（enum 显示名；database 自然键）")),
		mcp.WithString("description", mcp.Description("设计说明")),
		mcp.WithString("values_json", mcp.Description("enum 取值 JSON 数组")),
		mcp.WithString("tables_json", mcp.Description("database 表结构 JSON")),
		mcp.WithString("key_pattern", mcp.Description("redis_key 自然键：key 模式")),
		mcp.WithString("ttl", mcp.Description("redis_key 过期时间")),
		mcp.WithString("value_struct", mcp.Description("redis_key 值结构 JSON")),
		mcp.WithString("serialization", mcp.Description("redis_key 序列化格式")),
		mcp.WithString("scenario", mcp.Description("redis_key 使用场景说明")),
	), s.mcpDesignCreateVersion)

	// Agent-tools batch (2026-11-21), projection 2: the manifest's readonly entries
	// surface here too (one registry, two projections — chat in-process + MCP).
	// RiskWrite entries stay chat-only: external clients have no surface to answer
	// a confirm interrupt (the draft-upsert above remains the one external write
	// shape — draft-level, human-confirmed in the web UI).
	s.projectManifestTools(srv)

	s.mcpSrv = srv
	return srv
}

// projectManifestTools registers the agenttools manifest's readonly entries onto the
// MCP surface: schemas convert from the manifest's JSON-schema shape, annotations come
// from the risk tier (readonly ⇒ readOnly+idempotent+closed-world hints — hints, not
// guarantees; the real authorization runs per call on the principal).
func (s *Server) projectManifestTools(srv *mcpserver.MCPServer) {
	for _, e := range agenttools.Registry() {
		if e.Risk != agenttools.RiskReadonly {
			continue
		}
		entry := e
		opts := []mcp.ToolOption{
			mcp.WithDescription(entry.Description),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
		}
		props, _ := entry.Schema["properties"].(map[string]any)
		required := map[string]bool{}
		if req, ok := entry.Schema["required"].([]string); ok {
			for _, r := range req {
				required[r] = true
			}
		}
		for _, name := range slices.Sorted(maps.Keys(props)) {
			p, _ := props[name].(map[string]any)
			desc, _ := p["description"].(string)
			argOpts := []mcp.PropertyOption{mcp.Description(desc)}
			if required[name] {
				argOpts = append(argOpts, mcp.Required())
			}
			if enums, ok := p["enum"].([]string); ok && len(enums) > 0 {
				argOpts = append(argOpts, mcp.Enum(enums...))
			}
			switch p["type"] {
			case "integer", "number":
				opts = append(opts, mcp.WithNumber(name, argOpts...))
			default:
				opts = append(opts, mcp.WithString(name, argOpts...))
			}
		}
		srv.AddTool(mcp.NewTool(entry.Name, opts...), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			u := store.MCPPrincipal(ctx)
			if u == nil {
				return mcp.NewToolResultError("[PERM_DENIED] authentication required"), nil
			}
			args := req.GetArguments()
			// MCP callers may opt into one project (the chat surface sends it in
			// the request body). No project means no KB search, never a guess.
			projectID, _ := args["project_id"].(float64)
			language, _ := args["language"].(string)
			if language == "" {
				language = "zh"
			}
			deps := &agenttools.Deps{
				St: s.St, User: u, SessionID: 0, KB: s.KBSearch,
				ProjectID: int64(projectID), StorageRoot: s.storageRoot(), SCVHome: s.scvHome(), Language: language,
			}
			res, denied := agenttools.RunGuarded(ctx, entry, deps, args)
			detail, _ := json.Marshal(map[string]any{"tool": entry.Name, "args": args, "denied": denied})
			s.St.AuditVia(u.ID, u.Name, "mcp.tool", "agent_tool", 0, string(detail), "mcp", "")
			payload, _ := json.Marshal(map[string]any{"content": res.Content, "card": res.Card})
			return mcp.NewToolResultText(string(payload)), nil
		})
	}
}

// MCPServer exposes the embedded MCP server instance (the Task 9 perception agent connects
// in-process via partners/mcp InProcess): the HTTP /mcp surface and in-process perception share the same
// instance and tool registrations (spec: one instance, two surfaces).
func (s *Server) MCPServer() *mcpserver.MCPServer {
	return s.buildMCPServer()
}

// mountMCP mounts the /mcp HTTP surface: chained with s.authMiddleware first (unauthorized 401 before
// any MCP protocol handling), then a fiber adaptor into mark3labs StreamableHTTP.
// Stateless mode: each POST is an independent session with no Mcp-Session-Id dependency, so curl/AI clients
// can POST JSON-RPC directly.
func (s *Server) mountMCP(app *fiber.App) {
	httpFace := mcpserver.NewStreamableHTTPServer(s.buildMCPServer(),
		mcpserver.WithStateLess(true),
		mcpserver.WithHTTPContextFunc(s.mcpUserFromRequest),
	)
	app.All("/mcp", s.authMiddleware, adaptor.HTTPHandler(httpFace))
}

// mcpUserFromRequest injects the session user into the MCP tool handler ctx (the key lives in the store
// layer: the in-process perception agent injects Deps.Principal under the same key, shared by both surfaces). The adaptor does not
// pass fiber Locals through, so re-parse from the Bearer token (cookie fallback, same rule as authMiddleware);
// authMiddleware already blocks invalid sessions at the fiber layer, so a parse failure here only degrades to anonymous.
func (s *Server) mcpUserFromRequest(ctx context.Context, r *http.Request) context.Context {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token == "" {
		if ck, err := r.Cookie("sentia_token"); err == nil {
			token = ck.Value
		}
	}
	if token == "" {
		return ctx
	}
	if s.Auth != nil {
		u, _, err := s.Auth.Verify(token)
		if err != nil {
			return ctx
		}
		return store.WithMCPPrincipal(ctx, u)
	}
	u, err := s.St.UserBySession(token)
	if err != nil {
		return ctx
	}
	return store.WithMCPPrincipal(ctx, u)
}

// mcpAudit records one tools/call (action=mcp.tool, detail carries tool name and an argument digest).
// The user comes from the ctx injected on the HTTP surface; in-process callers (Task 9) without a principal record system.
func (s *Server) mcpAudit(ctx context.Context, tool string, repoID int64, args string) {
	var uid int64
	uname := "system"
	if u := store.MCPPrincipal(ctx); u != nil {
		uid, uname = u.ID, u.Name
	}
	detail := "tool=" + tool
	if args != "" {
		detail += " " + args
	}
	s.St.Audit(uid, uname, "mcp.tool", "repo", repoID, detail)
}

// mcpListFiles: listing of indexed files (repo_files table, a perception product).
func (s *Server) mcpListFiles(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	repoID, err := mcpRequireRepoID(req)
	if err != nil {
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] invalid repo_id parameter: %v", err), nil
	}
	s.mcpAudit(ctx, "sentia_repo_list_files", repoID, "")
	files, err := s.St.ListRepoFiles(repoID)
	if err != nil {
		return mcp.NewToolResultErrorf("[INTERNAL_ERROR] failed to read file index: %v", err), nil
	}
	type entry struct {
		Path     string `json:"path"`
		Size     int64  `json:"size"`
		Language string `json:"language"`
	}
	out := make([]entry, 0, len(files))
	for _, f := range files {
		out = append(out, entry{Path: f.Path, Size: f.Size, Language: sense.DetectLanguage(path.Ext(f.Path))})
	}
	return mcp.NewToolResultJSON(map[string]any{"files": out})
}

// mcpReadFile: windowed line read. limit clamping: <=0 takes the default 500, >2000 caps at 2000.
func (s *Server) mcpReadFile(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	repoID, err := mcpRequireRepoID(req)
	if err != nil {
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] invalid repo_id parameter: %v", err), nil
	}
	relPath, err := req.RequireString("path")
	if err != nil {
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] invalid path parameter: %v", err), nil
	}
	offset := max(req.GetInt("offset", 0), 0)
	limit := req.GetInt("limit", mcpReadDefaultLimit)
	if limit <= 0 {
		limit = mcpReadDefaultLimit
	}
	limit = min(limit, mcpReadMaxLimit)
	s.mcpAudit(ctx, "sentia_repo_read_file", repoID, fmt.Sprintf("path=%s offset=%d limit=%d", relPath, offset, limit))

	root, err := s.repoRoot(repoID)
	if err != nil {
		// R1: missing repo and unavailable local copy merge into REPO_NOT_FOUND.
		return mcp.NewToolResultErrorf("[REPO_NOT_FOUND] repo not found or local copy unavailable: %v", err), nil
	}
	fc, err := sense.ReadRepoFile(root, relPath, sense.LineWindow{Offset: offset, Limit: limit})
	if err != nil {
		return mcp.NewToolResultError(mcpReadErrMessage(err)), nil
	}
	return mcp.NewToolResultJSON(fc)
}

// mcpReadErrMessage renders the coded tool-error text for file read failures:
// sentinel-bound codes (path traversal / binary / too large) resolve via
// errcode.CodeOf and reuse the registry's English template; anything else
// falls back to INTERNAL_ERROR with the cause (spec 4.5).
func mcpReadErrMessage(err error) string {
	switch code := errcode.CodeOf(err); code {
	case errcode.REPO_FILE_PATH_TRAVERSAL, errcode.REPO_FILE_BINARY, errcode.REPO_FILE_TOO_LARGE:
		return "[" + string(code) + "] " + errcode.New(code).Message
	default:
		return "[INTERNAL_ERROR] " + errcode.New(errcode.INTERNAL_ERROR, err).Message
	}
}

// mcpGetKB: reads the KB documents produced by perception; optional kind filter.
func (s *Server) mcpGetKB(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	repoID, err := mcpRequireRepoID(req)
	if err != nil {
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] invalid repo_id parameter: %v", err), nil
	}
	kind := req.GetString("kind", "")
	s.mcpAudit(ctx, "sentia_repo_get_kb", repoID, "kind="+kind)
	docs, err := s.St.ListKBDocs(repoID)
	if err != nil {
		return mcp.NewToolResultErrorf("[INTERNAL_ERROR] failed to read knowledge base docs: %v", err), nil
	}
	if kind != "" {
		filtered := docs[:0]
		for _, d := range docs {
			if d.Kind == kind {
				filtered = append(filtered, d)
			}
		}
		docs = filtered
	}
	if len(docs) == 0 {
		if kind != "" {
			return mcp.NewToolResultErrorf("[KB_NOT_FOUND] repo %d has no knowledge base doc of kind=%s", repoID, kind), nil
		}
		return mcp.NewToolResultErrorf("[KB_NOT_FOUND] no knowledge base docs for repo %d (run perception first)", repoID), nil
	}
	type doc struct {
		Kind    string `json:"kind"`
		Content string `json:"content"`
	}
	out := make([]doc, 0, len(docs))
	for _, d := range docs {
		out = append(out, doc{Kind: d.Kind, Content: d.Content})
	}
	return mcp.NewToolResultJSON(map[string]any{"docs": out})
}

// mcpContextOverview: repo metadata + language breakdown + the four KB artifacts — one call yields the
// full context the perception agent (Task 9) needs.
func (s *Server) mcpContextOverview(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	repoID, err := mcpRequireRepoID(req)
	if err != nil {
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] invalid repo_id parameter: %v", err), nil
	}
	s.mcpAudit(ctx, "sentia_context_overview", repoID, "")
	repo, err := s.St.GetRepo(repoID)
	if err != nil {
		return mcp.NewToolResultErrorf("[REPO_NOT_FOUND] repo not found: %v", err), nil
	}
	files, _ := s.St.ListRepoFiles(repoID)
	langs := map[string]int{}
	for _, f := range files {
		langs[sense.DetectLanguage(path.Ext(f.Path))]++
	}
	docs, _ := s.St.ListKBDocs(repoID)
	kb := map[string]string{}
	for _, d := range docs {
		kb[d.Kind] = d.Content
	}
	return mcp.NewToolResultJSON(map[string]any{
		"repo": map[string]any{
			"id": repo.ID, "name": repo.Name, "url": repo.URL,
			"description": repo.Description, "default_branch": repo.DefaultBranch,
		},
		"file_count": len(files),
		"languages":  langs,
		"kb":         kb,
	})
}

// mcpDesignUpsertDraft (Task 9 write side): assembles the row by kind, then goes through store.
// UpsertDesignDraft (created / replaced / version_created); source is fixed
// to ai — human confirmation goes through the Web UI (Task 6 REST); the MCP surface only produces drafts.
// Write-side RBAC (spec §5.1: write tools require entity:write, including project-overlay scoping):
// mcpRequireDesignWrite first rejects missing principal/permission/nonexistent repo, then lets the write through.
func (s *Server) mcpDesignUpsertDraft(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	kind, err := req.RequireString("kind")
	if err != nil {
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] invalid kind parameter: %v", err), nil
	}
	repoID, err := mcpRequireRepoID(req)
	if err != nil {
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] invalid repo_id parameter: %v", err), nil
	}
	if denied := s.mcpRequireDesignWrite(ctx, repoID); denied != nil {
		return denied, nil
	}
	s.mcpAudit(ctx, "sentia_design_upsert_draft", repoID, "kind="+kind)

	switch store.DesignKind(kind) {
	case store.DesignKindEnum:
		code, err := req.RequireString("code")
		if err != nil {
			return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] enum requires code (natural key): %v", err), nil
		}
		id, action, err := s.St.UpsertDesignDraft(store.DesignKindEnum, &model.EnumDesign{
			RepoID: repoID, Code: code,
			Name:        req.GetString("name", ""),
			Description: req.GetString("description", ""),
			ValuesJSON:  req.GetString("values_json", ""),
			Source:      "ai",
		})
		return mcpUpsertResult(kind, action, id, err)
	case store.DesignKindDatabase:
		name, err := req.RequireString("name")
		if err != nil {
			return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] database requires name (natural key): %v", err), nil
		}
		id, action, err := s.St.UpsertDesignDraft(store.DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repoID, Name: name,
			Description: req.GetString("description", ""),
			TablesJSON:  req.GetString("tables_json", ""),
			Source:      "ai",
		})
		return mcpUpsertResult(kind, action, id, err)
	case store.DesignKindRedisKey:
		pattern, err := req.RequireString("key_pattern")
		if err != nil {
			return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] redis_key requires key_pattern (natural key): %v", err), nil
		}
		id, action, err := s.St.UpsertDesignDraft(store.DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID:        repoID,
			KeyPattern:    pattern,
			TTL:           req.GetString("ttl", ""),
			ValueStruct:   req.GetString("value_struct", ""),
			Serialization: req.GetString("serialization", ""),
			Scenario:      req.GetString("scenario", ""),
			Source:        "ai",
		})
		return mcpUpsertResult(kind, action, id, err)
	default:
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] kind must be enum|database|redis_key, got %q", kind), nil
	}
}

// mcpRequireDesignWrite authorizes write tools (spec §5.1): reject when the principal is missing (anonymous on the HTTP
// surface / no Principal injected in-process); the repo must exist (a draft must not point at a nonexistent
// repo_id); decision is AllowedWithProject(principal, entity:write, repo.ProjectID).
// Denials return a tool-level error result (the MCP StreamableHTTP transport does not map tool errors to HTTP
// status codes — the denial goes inside the JSON-RPC envelope as isError, the message carrying 403 semantics),
// and records an rbac.denied audit just like the Web-side requireProject; allowance returns nil.
func (s *Server) mcpRequireDesignWrite(ctx context.Context, repoID int64) *mcp.CallToolResult {
	u := store.MCPPrincipal(ctx)
	if u == nil {
		return mcp.NewToolResultErrorf("[PERM_DENIED] principal missing: write tools require a session user (HTTP) or a system principal (in-process)")
	}
	repo, err := s.St.GetRepo(repoID)
	if err != nil {
		return mcp.NewToolResultErrorf("[REPO_NOT_FOUND] repo not found: %v", err)
	}
	if !s.St.AllowedWithProject(u, "entity:write", repo.ProjectID) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			fmt.Sprintf("entity:write mcp sentia_design_upsert_draft repo=%d project=%d", repoID, repo.ProjectID))
		return mcp.NewToolResultErrorf("[PERM_DENIED] permission denied: entity:write required")
	}
	if !s.St.IsSysAdmin(u) && !s.St.IsProjectMember(u.ID, repo.ProjectID) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			fmt.Sprintf("entity:write mcp project membership repo=%d project=%d", repoID, repo.ProjectID))
		return mcp.NewToolResultErrorf("[PERM_DENIED] permission denied: project membership required")
	}
	return nil
}

// mcpUpsertResult uniformly converts store upsert results into tool returns. Task 11: the payload
// carries {action, kind, id} — the perception draft sink (eventRecorder) parses kind+id back out of
// this JSON for strict draft-id attribution (id=0 only on a tool error).
func mcpUpsertResult(kind, action string, id int64, err error) (*mcp.CallToolResult, error) {
	if err != nil {
		return mcp.NewToolResultErrorf("[INTERNAL_ERROR] failed to write draft: %v", err), nil
	}
	return mcp.NewToolResultJSON(map[string]any{"action": action, "kind": kind, "id": id})
}

// mcpDesignListDrafts: listing of the three design-draft kinds (status=draft only). redis_keys
// is queried directly (ListRedisKeys with a repos INNER JOIN — the perception repo row may not be ready).
func (s *Server) mcpDesignListDrafts(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	repoID := int64(req.GetInt("repo_id", 0))
	s.mcpAudit(ctx, "sentia_design_list_drafts", repoID, "")
	enums := []model.EnumDesign{}
	databases := []model.DatabaseDesign{}
	if list, err := s.St.ListDesigns(store.DesignKindEnum, repoID); err == nil {
		for _, r := range list.([]model.EnumDesign) {
			if r.Status == "draft" {
				enums = append(enums, r)
			}
		}
	}
	if list, err := s.St.ListDesigns(store.DesignKindDatabase, repoID); err == nil {
		for _, r := range list.([]model.DatabaseDesign) {
			if r.Status == "draft" {
				databases = append(databases, r)
			}
		}
	}
	redisKeys := []model.RedisKeyDesign{}
	rq := s.St.DB().Model(&model.RedisKeyDesign{}).Where("status = ?", "draft")
	if repoID > 0 {
		rq = rq.Where("repo_id = ?", repoID)
	}
	_ = rq.Order("id DESC").Find(&redisKeys).Error
	return mcp.NewToolResultJSON(map[string]any{
		"enums": enums, "databases": databases, "redis_keys": redisKeys,
	})
}

// mcpDesignListVersions lets an AI perceive existing designs and their version chains through
// the database. Rows are scoped by the same project/action rule as the design confirm endpoint.
func (s *Server) mcpDesignListVersions(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	u := store.MCPPrincipal(ctx)
	if u == nil {
		return mcp.NewToolResultError("[PERM_DENIED] principal missing: design version listing requires a session user"), nil
	}
	repoID := int64(req.GetInt("repo_id", 0))
	designID := req.GetString("design_id", "")
	s.mcpAudit(ctx, "sentia_design_list_versions", repoID, "design_id="+designID)
	rows, err := s.St.ListDesignVersionSummaries(repoID, designID)
	if err != nil {
		return mcp.NewToolResultErrorf("[INTERNAL_ERROR] failed to list design versions: %v", err), nil
	}
	visible := make([]store.DesignVersionSummary, 0, len(rows))
	for _, r := range rows {
		projectID := int64(0)
		if r.RepoID > 0 {
			if repo, err := s.St.GetRepo(r.RepoID); err == nil {
				projectID = repo.ProjectID
			}
		}
		if !s.canActOnProject(u, "entity:write", projectID) {
			continue
		}
		visible = append(visible, r)
	}
	return mcp.NewToolResultJSON(map[string]any{"versions": visible})
}

// mcpDesignCreateVersion is the explicit AI iteration entry: locate a confirmed design by natural
// key and start a new draft version. It never writes a confirmed or in_review status.
func (s *Server) mcpDesignCreateVersion(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	kind, err := req.RequireString("kind")
	if err != nil {
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] invalid kind parameter: %v", err), nil
	}
	repoID, err := mcpRequireRepoID(req)
	if err != nil {
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] invalid repo_id parameter: %v", err), nil
	}
	if denied := s.mcpRequireDesignWrite(ctx, repoID); denied != nil {
		return denied, nil
	}
	s.mcpAudit(ctx, "sentia_design_create_version", repoID, "kind="+kind)

	dk := store.DesignKind(kind)
	var key map[string]any
	var row any
	switch dk {
	case store.DesignKindEnum:
		code, err := req.RequireString("code")
		if err != nil {
			return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] enum requires code: %v", err), nil
		}
		key = map[string]any{"repo_id": repoID, "code": code}
		row = &model.EnumDesign{
			RepoID: repoID, Code: code, Name: req.GetString("name", ""),
			Description: req.GetString("description", ""), ValuesJSON: req.GetString("values_json", ""),
			Source: "ai",
		}
	case store.DesignKindDatabase:
		name, err := req.RequireString("name")
		if err != nil {
			return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] database requires name: %v", err), nil
		}
		key = map[string]any{"repo_id": repoID, "name": name}
		row = &model.DatabaseDesign{
			RepoID: repoID, Name: name, Description: req.GetString("description", ""),
			TablesJSON: req.GetString("tables_json", ""), Source: "ai",
		}
	case store.DesignKindRedisKey:
		pattern, err := req.RequireString("key_pattern")
		if err != nil {
			return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] redis_key requires key_pattern: %v", err), nil
		}
		key = map[string]any{"repo_id": repoID, "key_pattern": pattern}
		row = &model.RedisKeyDesign{
			RepoID: repoID, KeyPattern: pattern, TTL: req.GetString("ttl", ""),
			ValueStruct: req.GetString("value_struct", ""), Serialization: req.GetString("serialization", ""),
			Scenario: req.GetString("scenario", ""), Source: "ai",
		}
	default:
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] kind must be enum|database|redis_key, got %q", kind), nil
	}
	refID, err := s.St.FindDesignByNaturalKey(dk, key, designStatusConfirmedLiteral)
	if err != nil {
		return mcp.NewToolResultErrorf("[INTERNAL_ERROR] failed to look up design: %v", err), nil
	}
	if refID == 0 {
		return mcp.NewToolResultErrorf("[DESIGN_NOT_FOUND] no confirmed design for the given natural key"), nil
	}
	v, id, err := s.St.CreateDesignVersionForAI(store.RegistrySlugOf(dk), refID, row)
	if err != nil {
		if errors.Is(err, store.ErrDesignNoConfirmedVersion) {
			return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] no confirmed version: %v", err), nil
		}
		return mcp.NewToolResultErrorf("[INTERNAL_ERROR] failed to create version: %v", err), nil
	}
	return mcp.NewToolResultJSON(map[string]any{
		"action": "version_created", "kind": kind, "id": id,
		"design_id": v.DesignID, "version": v.Version,
	})
}

// designStatusConfirmedLiteral is the content-row projection of a confirmed design.
const designStatusConfirmedLiteral = "confirmed"
