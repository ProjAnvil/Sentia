// mcpserver.go：内嵌 MCP server（Task 2，mark3labs/mcp-go）——对外经 /mcp
// StreamableHTTP 面（Bearer 鉴权复用 authMiddleware，未授权 401 先于任何
// MCP 协议处理）；对内 Task 9 感知 agent 进程内复用同一实例（buildMCPServer
// 幂等）。只读四工具：文件清单 / 文件窗口读取 / KB 查询 / 上下文总览；
// Task 9 追加写侧两工具：设计草稿 upsert / 草稿清单；
// 每次 tools/call 落一条 action=mcp.tool 审计。
package server

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/sense"
	"sentia/internal/store"
)

// read 工具行窗口约束（brief 规定：缺省 500、上限 2000——sense.ReadRepoFile
// 本身不封顶，收敛只在此处做一次）。
const (
	mcpReadDefaultLimit = 500
	mcpReadMaxLimit     = 2000
)

// mcpRequireRepoID 解析 repo_id 参数（mcp RequireInt 返回 int，store 侧为 int64）。
func mcpRequireRepoID(req mcp.CallToolRequest) (int64, error) {
	v, err := req.RequireInt("repo_id")
	if err != nil {
		return 0, err
	}
	return int64(v), nil
}

// buildMCPServer 构造注册四个只读工具的 MCP server。幂等：实例缓存在
// Server 上，Handler() 重复调用与 Task 9 进程内直连拿到的是同一实例。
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

	// Task 9 写侧两工具（外部 AI 经 /mcp 面同样可用）：草稿 upsert 与清单。
	srv.AddTool(mcp.NewTool("sentia_design_upsert_draft",
		mcp.WithDescription("写入/替换一类设计草稿（同键已确认的行不动，返回 skipped_confirmed）。按 kind 填对应字段：enum 需 code；database 需 name；redis_key 需 key_pattern"),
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

	s.mcpSrv = srv
	return srv
}

// MCPServer 暴露内嵌 MCP server 实例（Task 9 感知 agent 经 partners/mcp
// InProcess 直连）：HTTP /mcp 面与进程内感知共用同一实例与工具注册（规格：
// 同一实例双面）。
func (s *Server) MCPServer() *mcpserver.MCPServer {
	return s.buildMCPServer()
}

// mountMCP 挂载 /mcp HTTP 面：链式先 s.authMiddleware（未授权 401，不进入
// 任何 MCP 协议处理），再经 fiber adaptor 转 mark3labs StreamableHTTP。
// stateless 模式：每个 POST 独立会话、不依赖 Mcp-Session-Id，curl/AI 客户端
// 可直接 POST JSON-RPC。
func (s *Server) mountMCP(app *fiber.App) {
	httpFace := mcpserver.NewStreamableHTTPServer(s.buildMCPServer(),
		mcpserver.WithStateLess(true),
		mcpserver.WithHTTPContextFunc(s.mcpUserFromRequest),
	)
	app.All("/mcp", s.authMiddleware, adaptor.HTTPHandler(httpFace))
}

// mcpUserFromRequest 把会话用户注入 MCP tool handler 的 ctx（键在 store 层：
// 进程内感知 agent 注入 Deps.Principal 走同一 key，双面共用）。adaptor 不透传
// fiber Locals，故从 Bearer（回退 cookie，与 authMiddleware 同一判定）重解析；
// authMiddleware 已在 fiber 层拦截无效会话，此处解析失败仅降级为匿名。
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
	u, err := s.St.UserBySession(token)
	if err != nil {
		return ctx
	}
	return store.WithMCPPrincipal(ctx, u)
}

// mcpAudit 记一次 tools/call（action=mcp.tool，detail 含工具名与参数摘要）。
// 用户取 HTTP 面注入的 ctx；进程内直连（Task 9）无主体时记 system。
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

// mcpListFiles：已索引文件清单（repo_files 表，感知产出）。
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

// mcpReadFile：行窗口读取。limit 收敛：<=0 取缺省 500，>2000 封顶 2000。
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

// mcpGetKB：读取感知产出的 KB 文档；kind 可选过滤。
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

// mcpContextOverview：repo 元信息 + 语言构成 + KB 四件套，一次调用拿到
// 感知 agent（Task 9）所需的完整上下文。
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

// mcpDesignUpsertDraft（Task 9 写侧）：按 kind 组装行后走 store.
// UpsertDesignDraft（created / replaced / skipped_confirmed），source 固定
// ai——人工确认走 Web 界面（Task 6 REST），MCP 面只产草稿。
// 写侧 RBAC（规格 §5.1：写工具要求 entity:write，含项目叠加限定）：
// mcpRequireDesignWrite 先拒绝无主体/无权限/不存在 repo，再放行落库。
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
		action, err := s.St.UpsertDesignDraft(store.DesignKindEnum, &model.EnumDesign{
			RepoID: repoID, Code: code,
			Name:        req.GetString("name", ""),
			Description: req.GetString("description", ""),
			ValuesJSON:  req.GetString("values_json", ""),
			Source:      "ai",
		})
		return mcpUpsertResult(action, err)
	case store.DesignKindDatabase:
		name, err := req.RequireString("name")
		if err != nil {
			return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] database requires name (natural key): %v", err), nil
		}
		action, err := s.St.UpsertDesignDraft(store.DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repoID, Name: name,
			Description: req.GetString("description", ""),
			TablesJSON:  req.GetString("tables_json", ""),
			Source:      "ai",
		})
		return mcpUpsertResult(action, err)
	case store.DesignKindRedisKey:
		pattern, err := req.RequireString("key_pattern")
		if err != nil {
			return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] redis_key requires key_pattern (natural key): %v", err), nil
		}
		action, err := s.St.UpsertDesignDraft(store.DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID:        repoID,
			KeyPattern:    pattern,
			TTL:           req.GetString("ttl", ""),
			ValueStruct:   req.GetString("value_struct", ""),
			Serialization: req.GetString("serialization", ""),
			Scenario:      req.GetString("scenario", ""),
			Source:        "ai",
		})
		return mcpUpsertResult(action, err)
	default:
		return mcp.NewToolResultErrorf("[VALIDATION_INVALID_PARAM] kind must be enum|database|redis_key, got %q", kind), nil
	}
}

// mcpRequireDesignWrite 写工具授权（规格 §5.1）：主体缺失（HTTP 面匿名 /
// 进程内未注入 Principal）拒绝；repo 必须存在（草稿不得指向不存在的
// repo_id）；判定 AllowedWithProject(主体, entity:write, repo.ProjectID)。
// 拒绝返回工具级错误结果（MCP StreamableHTTP 传输不把工具错误映射为 HTTP
// 状态码——denial 走 JSON-RPC envelope 内 isError，消息携带 403 语义），
// 并与 Web 面 requireProject 同款落 rbac.denied 审计；放行返回 nil。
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
	return nil
}

// mcpUpsertResult 统一把 store upsert 结果转为工具返回。
func mcpUpsertResult(action string, err error) (*mcp.CallToolResult, error) {
	if err != nil {
		return mcp.NewToolResultErrorf("[INTERNAL_ERROR] failed to write draft: %v", err), nil
	}
	return mcp.NewToolResultJSON(map[string]any{"action": action})
}

// mcpDesignListDrafts：三类设计草稿清单（只列 status=draft）。redis_keys
// 直查（ListRedisKeys 带 repos INNER JOIN，感知中 repo 行未必就绪）。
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
