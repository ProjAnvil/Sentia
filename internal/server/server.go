// Package server 暴露全部 REST API、SSE chatbot 与内嵌 SPA。基于 Fiber。
package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"runtime/debug"

	"github.com/ProjAnvil/knot/backend"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/chatbot"
	"sentia/internal/ddl"
	"sentia/internal/errcode"
	"sentia/internal/gitutil"
	"sentia/internal/graph"
	"sentia/internal/knotapi"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/prddoc"
	"sentia/internal/probe"
	"sentia/internal/secrets"
	"sentia/internal/sense"
	"sentia/internal/store"
	"sentia/internal/webui"
	"sentia/internal/workflow"
)

type Server struct {
	St            *store.Store
	Vault         *secrets.Vault
	Engine        *workflow.Engine
	Bot           *chatbot.Bot
	LLM           llm.Provider
	Addr          string
	DataDir       string
	G             *graph.Graph
	ProbeDisabled []string
	Knot          *knot.Knot           // 嵌入的 API 管理引擎（每进程一个，供 chatbot/workflow 直接调 Import/Export）
	mcpSrv        *mcpserver.MCPServer // 内嵌 MCP server 缓存实例（buildMCPServer 幂等；Task 9 感知 agent 进程内复用）
	// agentExecutorsMounted 执行器注册幂等标志（mountAgentRoutes；Handler()
	// 重复调用时避免重复 RegisterExecutor）。
	agentExecutorsMounted bool
}

func New(st *store.Store, vault *secrets.Vault, e *workflow.Engine, b *chatbot.Bot, p llm.Provider, addr, dataDir string, g *graph.Graph) (*Server, error) {
	// Knot 引擎每进程仅创建一次（表前缀为进程级全局）；失败即启动失败，避免带病运行。
	k, err := knotapi.New(st.DB())
	if err != nil {
		return nil, fmt.Errorf("knot engine init failed: %w", err)
	}
	// 旧自研 A3 数据（apis 表）迁移到 Knot 表：幂等；失败仅告警，不阻断启动。
	if err := knotapi.MigrateLegacyAPIs(st.DB()); err != nil {
		log.Printf("server: 旧接口数据迁移失败（已回滚，下次启动重试）: %v", err)
	}
	// repo_groups 关联回填（ADR 0003：存量库同名弱关联一次性固化为关联表行；幂等）。
	if err := knotapi.BackfillRepoGroups(st.DB()); err != nil {
		log.Printf("server: repo 分组关联回填失败: %v", err)
	}
	s := &Server{St: st, Vault: vault, Engine: e, Bot: b, LLM: p, Addr: addr, DataDir: dataDir, G: g, Knot: k}
	// sentinel 挂码（错误码规格 §4.3/§4.4，5 条）：store/sense 导出 sentinel
	// 原样保留，仅在此绑定到注册表码——未显式挂码的出口经 Respond 第 2 级
	// 解码自动获得对应 code。幂等：同一 sentinel 重复注册为 no-op。
	errcode.RegisterSentinel(store.ErrNotFound, errcode.NOT_FOUND)
	errcode.RegisterSentinel(store.ErrPerceptionRunning, errcode.PERCEPTION_RUNNING)
	errcode.RegisterSentinel(sense.ErrTraversal, errcode.REPO_FILE_PATH_TRAVERSAL)
	errcode.RegisterSentinel(sense.ErrBinary, errcode.REPO_FILE_BINARY)
	errcode.RegisterSentinel(sense.ErrTooLarge, errcode.REPO_FILE_TOO_LARGE)
	// T7 state-machine guard sentinels (spec §8-P1.2, §3.2 rows landing in
	// store/agent.go, store/workflow.go and store/entities.go): plain store
	// errors bound to their domain codes so guards surface coded exits.
	errcode.RegisterSentinel(store.ErrPipelineStateInvalid, errcode.PIPELINE_STATE_INVALID)
	errcode.RegisterSentinel(store.ErrSpecVersionNotFound, errcode.SPEC_VERSION_NOT_FOUND)
	errcode.RegisterSentinel(store.ErrSpecNotFrozen, errcode.SPEC_NOT_FROZEN)
	errcode.RegisterSentinel(store.ErrRunStateInvalid, errcode.RUN_STATE_INVALID)
	errcode.RegisterSentinel(store.ErrGateNotWaiting, errcode.GATE_NOT_WAITING)
	errcode.RegisterSentinel(store.ErrGateReasonRequired, errcode.GATE_REASON_REQUIRED)
	errcode.RegisterSentinel(store.ErrFeatureStateInvalid, errcode.FEATURE_STATE_INVALID)
	// gate 等待通知：审计 + CI webhook（确认人通过订阅的机器人接收）。
	e.OnGateWait = func(featureID int64, nodeID, title string) {
		s.St.Audit(0, "system", "gate.pending", "workflow", featureID, fmt.Sprintf("%s %s 等待确认", nodeID, title))
		s.notifyGateWebhook(featureID, nodeID, title)
	}
	return s, nil
}

// notifyGateWebhook 向 ci.webhook 推送 gate.pending 事件（未配置则跳过）。
func (s *Server) notifyGateWebhook(featureID int64, nodeID, title string) {
	url := s.St.GetSetting("ci.webhook")
	if url == "" {
		url = os.Getenv("SENTIA_CI_WEBHOOK")
	}
	if url == "" {
		return
	}
	feat, err := s.St.GetFeature(featureID)
	featTitle := ""
	if err == nil {
		featTitle = feat.Title
	}
	body, _ := json.Marshal(map[string]any{
		"event": "gate.pending", "node": nodeID, "node_title": title,
		"feature_id": featureID, "feature_title": featTitle,
		"message":    fmt.Sprintf("功能「%s」的 %s %s 已就绪，等待 gate 确认", featTitle, nodeID, title),
	})
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}

// probeDisabled 运行时读设置（网页可配），环境变量为兜底。
func (s *Server) probeDisabled() []string {
	v := s.St.GetSetting("probe.disabled")
	if v == "" {
		v = os.Getenv("SENTIA_PROBE_DISABLE")
	}
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

// touchGraph 物料变更后防抖重建图谱（G1）。
func (s *Server) touchGraph() {
	if s.G != nil {
		s.G.RefreshDebounced()
	}
}

// userOf 取当前登录用户。
func userOf(c *fiber.Ctx) *model.User {
	u, _ := c.Locals("user").(*model.User)
	return u
}

// require 检查 RBAC；拒绝时记审计并返回 fiber 错误（由 ErrorHandler 统一输出，避免重复写响应）。
func (s *Server) require(c *fiber.Ctx, action string) (*model.User, error) {
	u := userOf(c)
	if err := s.St.Require(u, action); err != nil {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, action+" "+c.Method()+" "+c.Path())
		return nil, errcode.New(errcode.PERM_DENIED, action)
	}
	return u, nil
}

// requireProject RBAC v2 项目维度判定（规格 DR2/DR5）：全局矩阵允许 ∨ 项目叠加
// 允许（projectID 由调用方从 body/query/资源反查解析）。拒绝审计附项目 id。
func (s *Server) requireProject(c *fiber.Ctx, action string, projectID int64) (*model.User, error) {
	u := userOf(c)
	if !s.St.AllowedWithProject(u, action, projectID) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			fmt.Sprintf("%s %s %s project=%d", action, c.Method(), c.Path(), projectID))
		return nil, errcode.New(errcode.PERM_DENIED, action)
	}
	return u, nil
}

// scopeProjectList 列表收敛（DR4）：系统管理员 project_id 原样（0=全部，all=true）；
// 普通用户 0 → 成员项目合集；指定非成员项目 → 空集（返回空列表而非 403，避免探测）。
func (s *Server) scopeProjectList(c *fiber.Ctx, q int64) (ids []int64, all bool) {
	u := userOf(c)
	if u == nil || s.St.IsSysAdmin(u) {
		return nil, true
	}
	members := s.St.MemberProjectIDs(u.ID)
	if q > 0 {
		for _, id := range members {
			if id == q {
				return []int64{q}, false
			}
		}
		return []int64{}, false
	}
	return members, false
}

// bodyErr 统一 400 出口：挂 VALIDATION_INVALID_BODY 码，parse 错误作为
// 模板 {err} 参数透传（全部 bodyErr 调用点随本函数一次性挂码）。
func bodyErr(c *fiber.Ctx, err error) error {
	return errcode.Fail(c, errcode.VALIDATION_INVALID_BODY, err)
}

func idParam(c *fiber.Ctx, name string) (int64, error) {
	return strconv.ParseInt(c.Params(name), 10, 64)
}

// ---------- 路由 ----------

func (s *Server) Handler() *fiber.App {
	app := fiber.New(fiber.Config{
		BodyLimit: 32 << 20, // OpenAPI 导入与 PRD 上传
		// 错误统一出口（错误码规格 §4.2/§4.3）：四级解码后恒输出
		// {"error": "<EN>", "code": "<CODE>"} 并附结构化日志。
		ErrorHandler: func(c *fiber.Ctx, err error) error { return errcode.Respond(c, err) },
	})

	// 认证
	app.Use(recover.New(recover.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c *fiber.Ctx, e any) {
			fmt.Printf("[panic] %s %s: %v\n%s", c.Method(), c.Path(), e, debug.Stack())
		},
	}))
	app.Post("/api/auth/login", s.handleLogin)
	app.Post("/api/auth/logout", s.handleLogout)

	api := app.Group("/api", s.authMiddleware)
	// 读侧 RBAC（A7）：GET 统一要求 feature:read；白名单为登录态/引导/chat 自身数据。
	api.Use(func(c *fiber.Ctx) error {
		if c.Method() != fiber.MethodGet {
			return c.Next()
		}
		p := c.Path()
		if p == "/api/auth/me" || p == "/api/onboarding" || strings.HasPrefix(p, "/api/chat") {
			return c.Next()
		}
		// /apis 等被 group 前缀匹配误伤的路径没有注入用户，放行给 SPA。
		if userOf(c) == nil {
			return c.Next()
		}
		_, err := s.require(c, "feature:read")
		if err != nil {
			return err
		}
		return c.Next()
	})
	api.Get("/auth/me", s.handleMe)
	api.Get("/menus", s.handleMenus)
	api.Get("/stats/dashboard", s.handleDashboard)

	// C 层：组织与权限
	api.Get("/users", s.handleUsers)
	api.Post("/users", s.handleCreateUser)
	api.Put("/users/:id", s.handleUpdateUser)
	api.Delete("/users/:id", s.handleDeleteUser)
	api.Post("/users/:id/password", s.handleSetPassword)
	api.Post("/users/:id/groups", s.handleSetUserGroup)
	api.Get("/groups", s.handleGroups)
	api.Get("/groups/:name/members", s.handleGroupMembers)
	api.Get("/matrix", s.handleMatrix)
	api.Put("/matrix", s.handleSetMatrix)

	// A1 项目
	api.Get("/projects", s.handleProjects)
	api.Post("/projects", s.handleCreateProject)
	api.Put("/projects/:id", s.handleUpdateProject)
	api.Delete("/projects/:id", s.handleDeleteProject)
	api.Get("/projects/:id/members", s.handleProjectMembers)
	api.Post("/projects/:id/members", s.handleAddProjectMember)
	api.Delete("/projects/:id/members/:uid", s.handleRemoveProjectMember)

	// A2 代码库
	api.Get("/repos", s.handleRepos)
	api.Post("/repos", s.handleCreateRepo)
	// 扫描接入（RepoScan P0）：目录探查只读预览，不落库；导入复用 POST /repos
	api.Post("/repos/scan-disk", s.handleScanDisk)
	// 目录浏览器（Browse 按钮）：列一级子目录供 FolderPicker 选择（服务端视角）
	api.Get("/fs/browse", s.handleFSBrowse)
	api.Put("/repos/:id", s.handleUpdateRepo)
	api.Delete("/repos/:id", s.handleDeleteRepo)
	api.Post("/repos/:id/scan", s.handleScanRepo)
	api.Post("/repos/:id/perceive", s.handlePerceiveRepo)
	// 感知任务读侧（Task 10 UI 轮询）：最近一次任务状态/结果。
	api.Get("/repos/:id/perception/latest", s.handleLatestPerception)
	api.Get("/repos/:id/files", s.handleRepoFiles)
	// 单文件内容读取（UI 文件查看器）：读侧，登录 + 读侧 RBAC 即可
	api.Get("/repos/:id/file", s.handleRepoFile)
	api.Get("/repos/:id/kb", s.handleKBDocs)
	api.Post("/repos/:id/kb", s.handleGenKB)
	// repo ↔ Knot 分组关联（ADR 0003，Sentia 自维护；写权限同 repo 更新）
	api.Get("/repos/:id/groups", s.handleRepoGroups)
	api.Put("/repos/:id/groups", s.handleSetRepoGroups)
	// 全量挂靠映射（读侧）：设置页反查 groupId→repos
	api.Get("/repo-groups", s.handleRepoGroupLinks)

	// A3 API 接口：数据面已全部切换到嵌入的 Knot 引擎，CRUD/导入/导出统一走
	// /api/knot/*（见下方 Mount）；旧 /api/apis 与 /api/repos/:id/openapi 已删除。

	// A4 数据库 / 缓存
	api.Get("/databases", s.handleDatabases)
	api.Post("/databases", s.handleCreateDatabase)
	api.Delete("/databases/:id", s.handleDeleteDatabase)
	api.Post("/databases/:id/snapshot", s.handleSnapshot)
	api.Get("/databases/:id/snapshots", s.handleSnapshots)
	api.Get("/databases/:id/diffs", s.handleDiffs)
		api.Get("/redis-keys", s.handleRedisKeys)
		api.Post("/redis-keys", s.handleCreateRedisKey)
		api.Delete("/redis-keys/:id", s.handleDeleteRedisKey)
		// 设计物料 v2（Task 6）：enum / database 设计 CRUD + 确认/驳回。
		// 一套 handler 经 kind 参数分派两张表；redis_key 设计沿用上方旧端点。
		s.mountDesignRoutes(api, "/enum-designs", store.DesignKindEnum)
		s.mountDesignRoutes(api, "/database-designs", store.DesignKindDatabase)

	// A5 测试用例
	api.Get("/test-cases", s.handleTestCases)
	api.Post("/test-cases", s.handleCreateTestCase)
	api.Put("/test-cases/:id", s.handleUpdateTestCase)
	api.Delete("/test-cases/:id", s.handleDeleteTestCase)

	// A6 模板
	api.Get("/templates", s.handleTemplates)
	api.Post("/templates", s.handleCreateTemplate)
	api.Get("/templates/:id", s.handleGetTemplate)
	api.Put("/templates/:id", s.handleUpdateTemplate)

	// A8 周期
	api.Get("/sprints", s.handleSprints)
	api.Post("/sprints", s.handleCreateSprint)
	api.Delete("/sprints/:id", s.handleDeleteSprint)
	// sprint × 微服务推导聚合（规格 §9.1：经 feature 级联推导，不落表）
	api.Get("/sprints/:id/services", s.handleSprintServices)

	// A9 feature
	api.Get("/features", s.handleFeatures)
	api.Post("/features", s.handleCreateFeature)
	api.Get("/features/:id", s.handleGetFeature)
	api.Put("/features/:id", s.handleUpdateFeature)
	api.Delete("/features/:id", s.handleDeleteFeature)
	api.Post("/features/:id/advance", s.handleAdvanceFeature)
	api.Post("/features/:id/prd", s.handleUploadPRD)
	api.Put("/features/:id/spec", s.handleSaveSpec)
	api.Put("/features/:id/plan", s.handleSavePlan)
	api.Get("/features/:id/specs", s.handleListSpecs)

	// 物料关联 v2（规格 §9.2）：PRD↔repo 一跳声明（与 B 层条目挂靠并存）
	api.Get("/features/:id/repos", s.handleFeatureRepos)
	api.Put("/features/:id/repos", s.handleSetFeatureRepos)
	// 系统需求实体（规格 §9.3）：feature × repo 的微服务级需求单元
	api.Get("/features/:id/system-requirements", s.handleSystemRequirements)
	api.Post("/features/:id/system-requirements", s.handleCreateSystemRequirement)
	api.Post("/features/:id/system-requirements/generate-defaults", s.handleGenerateDefaultSysReqs)
	api.Put("/system-requirements/:id", s.handleUpdateSystemRequirement)
	api.Delete("/system-requirements/:id", s.handleDeleteSystemRequirement)

	// G1 物料图谱
	api.Get("/graph/impact", s.handleGraphImpact)

	// A10 发布记录
	api.Get("/releases", s.handleReleases)
	api.Put("/releases/:id", s.handleUpdateRelease)
	api.Post("/releases/:id/archive", s.handleArchiveRelease)
	api.Post("/releases/:id/resend-webhook", s.handleResendWebhook)

	// A11 环境探测
	api.Get("/probes", s.handleProbes)
	api.Post("/probes/refresh", s.handleRefreshProbes)

	// B 层 workflow
	api.Get("/features/:id/requirements", s.handleRequirements)
	api.Put("/requirements/:id", s.handleUpdateRequirement)
	api.Delete("/requirements/:id", s.handleDeleteRequirement)
	api.Put("/requirements/:id/repos", s.handleSetReqRepos)
	api.Post("/features/:id/runs", s.handleStartRun)
	api.Get("/features/:id/runs", s.handleListRuns)
	api.Get("/runs/:id", s.handleGetRun)
	api.Get("/runs/:id/nodes", s.handleRunNodes)
	api.Post("/runs/:id/nodes/:node/approve", s.handleGateApprove)
	api.Post("/runs/:id/nodes/:node/reject", s.handleGateReject)
	api.Post("/runs/:id/nodes/:node/branch", s.handleBranch)
	api.Post("/runs/:id/pause", s.handlePause)
	api.Post("/runs/:id/resume", s.handleResume)
	api.Get("/gates/pending", s.handleGatesPending)
	api.Post("/runs/:id/nodes/:node/rerun", s.handleRerunNode)
	api.Get("/features/:id/artifacts", s.handleArtifacts)

	// D 层 chatbot
	api.Get("/chat/sessions", s.handleChatSessions)
	api.Post("/chat/sessions", s.handleNewChatSession)
	api.Get("/chat/sessions/:id/messages", s.handleChatMessages)
	api.Post("/chat", s.handleChat)

	// 平台设置（网页配置）
	api.Get("/settings", s.handleListSettings)
	api.Put("/settings", s.handlePutSetting)
	api.Post("/settings/test-llm", s.handleTestLLM)

	// 首次使用引导
	api.Get("/onboarding", s.handleOnboarding)

	// 审计
	api.Get("/audit", s.handleAudit)

	// E 层 agent 执行（流水线/插件/执行器，SPEC-AE T9）
	s.mountAgentRoutes(api)

	// Knot API 管理（A3 增强侧）：路由挂 /api/knot，认证复用上方 /api group 的
	// authMiddleware 与 GET 读侧 RBAC（Fiber 中间件按注册顺序前缀匹配，Mount 必须在其后）。
	// Mount 对同一引擎幂等，Handler() 重复调用不会重复注册路由。
	if s.Knot != nil {
		s.Knot.Mount(app)
	}

	// 内嵌 MCP server（Task 2）：/mcp StreamableHTTP 面，链式先 authMiddleware
	//（未授权 401）再经 adaptor 转 mark3labs handler，见 mcpserver.go。
	s.mountMCP(app)

	// 内嵌 SPA
	dist, err := fs.Sub(webui.FS, "dist")
	if err != nil {
		dist = webui.FS
	}
	app.Get("/*", func(c *fiber.Ctx) error {
		// API 路径不走 SPA 兜底：已删路由（如 /api/apis）应 404 而非回 HTML。
		if strings.HasPrefix(c.Path(), "/api/") {
			return errcode.Fail(c, errcode.NOT_FOUND)
		}
		p := strings.TrimPrefix(c.Path(), "/")
		if p == "" {
			p = "index.html"
		}
		f, err := dist.Open(p)
		if err != nil {
			// SPA fallback
			p = "index.html"
			f, err = dist.Open(p)
			if err != nil {
				return c.Status(fiber.StatusNotFound).SendString("not found")
			}
		}
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			f.Close()
			p = "index.html"
			f, err = dist.Open(p)
			if err != nil {
				return c.Status(fiber.StatusNotFound).SendString("not found")
			}
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).SendString("read error")
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".html":
			c.Set("Content-Type", "text/html; charset=utf-8")
		case ".js":
			c.Set("Content-Type", "application/javascript; charset=utf-8")
		case ".css":
			c.Set("Content-Type", "text/css; charset=utf-8")
		case ".svg":
			c.Set("Content-Type", "image/svg+xml")
		default:
			c.Set("Content-Type", "application/octet-stream")
		}
		return c.Send(data)
	})
	return app
}

// authMiddleware 校验 Bearer token 或 cookie，注入当前用户。
// 处理 /api 与 /api/ 前缀及内嵌 MCP 的 /mcp（Task 2）；/apis 等前端路由放行给 SPA。
func (s *Server) authMiddleware(c *fiber.Ctx) error {
	p := c.Path()
	if p != "/api" && !strings.HasPrefix(p, "/api/") && p != "/mcp" && !strings.HasPrefix(p, "/mcp/") {
		return c.Next()
	}
	token := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
	if token == "" {
		token = c.Cookies("sentia_token")
	}
	u, err := s.St.UserBySession(token)
	if err != nil {
		return errcode.Fail(c, errcode.AUTH_UNAUTHENTICATED)
	}
	c.Locals("user", u)
	return c.Next()
}

// ---------- 认证 ----------

func (s *Server) handleLogin(c *fiber.Ctx) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	u, err := s.St.GetUserByEmail(body.Email)
	if err != nil || s.St.CheckPassword(u, body.Password) != nil {
		if err == nil {
			s.St.Audit(u.ID, u.Name, "auth.login.failed", "user", u.ID, "")
		}
		return errcode.Fail(c, errcode.AUTH_INVALID_CREDENTIALS)
	}
	token, err := s.St.CreateSession(u.ID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "auth.login", "user", u.ID, "")
	return c.JSON(fiber.Map{"token": token, "user": u})
}

func (s *Server) handleLogout(c *fiber.Ctx) error {
	token := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
	_ = s.St.DeleteSession(token)
	c.ClearCookie("sentia_token")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleMe(c *fiber.Ctx) error {
	u := userOf(c)
	groups, _ := s.St.GroupsOf(u.ID)
	return c.JSON(fiber.Map{
		"user": u, "groups": groups, "llm_available": s.LLM.Available(),
	})
}

// handleMenus 当前用户可见菜单（RBAC v2 DR1：global 纯全局矩阵，project 允许
// 项目叠加）。前端随登录拉取缓存，作侧栏与设置分区的唯一来源。
func (s *Server) handleMenus(c *fiber.Ctx) error {
	menus, err := s.St.VisibleMenus(userOf(c))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(menus)
}

func (s *Server) handleDashboard(c *fiber.Ctx) error {
	feats, err := s.St.ListFeatures(0)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	byState := map[string]int{}
	for _, f := range feats {
		byState[f.State]++
	}
	cycle, _ := s.St.FeatureCycleStats()
	repos, _ := s.St.ListRepos(0)
	apiCount, _ := knotapi.CountAPIs(s.St.DB())
	probes, _ := s.St.ListProbes()
	process := s.St.ProcessStats()
	return c.JSON(fiber.Map{
		"features_by_state": byState, "feature_total": len(feats),
		"cycle": cycle, "repo_count": len(repos), "api_count": apiCount,
		"probe_count": len(probes), "process": process,
	})
}

// ---------- C 层 ----------

func (s *Server) handleUsers(c *fiber.Ctx) error {
	users, err := s.St.ListUsers()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(users)
}

func (s *Server) handleCreateUser(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	var body struct {
		Email    string   `json:"email"`
		Name     string   `json:"name"`
		Password string   `json:"password"`
		IsAdmin  bool     `json:"is_admin"`
		Groups   []string `json:"groups"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	nu, err := s.St.CreateUser(body.Email, body.Name, body.Password, body.IsAdmin, body.Groups)
	if err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "user.create", "user", nu.ID, body.Email)
	return c.JSON(nu)
}

func (s *Server) handleUpdateUser(c *fiber.Ctx) error {
	me := userOf(c)
	id, _ := idParam(c, "id")
	if me.ID != id && !me.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "only self or admin")
	}
	var body struct {
		Name        string `json:"name"`
		IsAdmin     bool   `json:"is_admin"`
		ActiveGroup string `json:"active_group"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// 防提权：is_admin 仅管理员可改；普通用户改自己时强制保持 false
	if !me.IsAdmin {
		body.IsAdmin = false
	}
	if err := s.St.UpdateUser(id, body.Name, body.IsAdmin, body.ActiveGroup); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(me.ID, me.Name, "user.update", "user", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteUser(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if id == u.ID {
		return bodyErr(c, errors.New("cannot delete yourself"))
	}
	if err := s.St.DeleteUser(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "user.delete", "user", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSetPassword(c *fiber.Ctx) error {
	me := userOf(c)
	id, _ := idParam(c, "id")
	if me.ID != id && !me.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "only self or admin")
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetPassword(id, body.Password); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSetUserGroup(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	var body struct {
		Group  string `json:"group"`
		Member bool   `json:"member"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetUserGroup(id, body.Group, body.Member); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "user.group", "user", id, fmt.Sprintf("%s=%v", body.Group, body.Member))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleGroups(c *fiber.Ctx) error {
	groups, err := s.St.ListGroups()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(groups)
}

func (s *Server) handleGroupMembers(c *fiber.Ctx) error {
	members, err := s.St.GroupMembers(c.Params("name"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(members)
}

func (s *Server) handleMatrix(c *fiber.Ctx) error {
	m, err := s.St.ListMatrix()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(m)
}

func (s *Server) handleSetMatrix(c *fiber.Ctx) error {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	var body model.RoleMatrixEntry
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetMatrix(body.Role, body.Action, body.Allowed); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "matrix.update", "role_matrix", 0, fmt.Sprintf("%s %s=%v", body.Role, body.Action, body.Allowed))
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A1 项目 ----------

func (s *Server) handleProjects(c *fiber.Ctx) error {
	list, err := s.St.ListProjects()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateProject(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write") // DR10：项目管理属组织级配置
	if err != nil {
		return err
	}
	var p model.Project
	if err := c.BodyParser(&p); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(p.Name) == "" {
		return bodyErr(c, errors.New("project name must not be empty"))
	}
	if err := s.St.CreateProject(&p); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "project.create", "project", p.ID, p.Name)
	s.touchGraph()
	s.St.IndexEntity(store.ChunkSource{EntityType: "project", EntityID: p.ID, Title: "项目 " + p.Name, Text: p.Name + "\n" + p.Description})
	return c.JSON(p)
}

func (s *Server) handleUpdateProject(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	var p model.Project
	if err := c.BodyParser(&p); err != nil {
		return bodyErr(c, err)
	}
	p.ID = id
	if err := s.St.UpdateProject(&p); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.update", "project", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteProject(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if err := s.St.DeleteProject(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.delete", "project", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleProjectMembers(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListProjectMembers(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleAddProjectMember(c *fiber.Ctx) error {
	pid, _ := idParam(c, "id")
	// DR10：本项目 owner/maintainer 经项目叠加 org:write 可管本项目成员
	u, err := s.requireProject(c, "org:write", pid)
	if err != nil {
		return err
	}
	var body struct {
		UserID int64  `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetProjectMember(pid, body.UserID, body.Role); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.member", "project", pid, fmt.Sprintf("user=%d role=%s", body.UserID, body.Role))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleRemoveProjectMember(c *fiber.Ctx) error {
	pid, _ := idParam(c, "id")
	uid, _ := idParam(c, "uid")
	u, err := s.requireProject(c, "org:write", pid) // DR10：项目内成员管理
	if err != nil {
		return err
	}
	if err := s.St.RemoveProjectMember(pid, uid); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.member.remove", "project", pid, fmt.Sprintf("user=%d", uid))
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A2 代码库 ----------

// handleRepos 取 repo 列表；?project_id= 按项目过滤（规格 §4.1：0/缺省 = 全部）。
func (s *Server) handleRepos(c *fiber.Ctx) error {
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.Repo{}
	if all {
		l, err := s.St.ListRepos(q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4：非系统管理员收敛为成员项目合集
			l, _ := s.St.ListRepos(id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

// senseSem 限制注册后异步感知的并发数（扫描接入批量注册时避免克隆/索引 IO 风暴）。
var senseSem = make(chan struct{}, 3)

func (s *Server) handleCreateRepo(c *fiber.Ctx) error {
	u, err := s.requireAnyProject(c, "entity:write")
	if err != nil {
		return err
	}
	var body struct {
		model.Repo
		Token string `json:"token"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// 指定项目归属时须为成员项目（叠加路径）；project_id=0 未关联仅全局可建
	if body.Repo.ProjectID > 0 && !s.St.Allowed(u, "entity:write") {
		if _, err := s.requireProject(c, "entity:write", body.Repo.ProjectID); err != nil {
			return err
		}
	}
	tokenEnc, err := s.Vault.Encrypt(body.Token)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if err := s.St.CreateRepo(&body.Repo, tokenEnc); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.create", "repo", body.Repo.ID, body.Repo.Name)
	// A2-2 注册后自动感知：异步触发一次（复用手动 scan 的 SenseRepo 逻辑；
	// 克隆大仓可达分钟级，不拖长注册响应）。失败仅记日志，可手动 scan 补。
	go func(repoID int64) {
		senseSem <- struct{}{}
		defer func() { <-senseSem }()
		if _, err := s.SenseRepo(repoID, false); err != nil {
			log.Printf("repo %d 注册后自动感知失败（可手动 scan 重试）: %v", repoID, err)
			return
		}
		s.touchGraph()
	}(body.Repo.ID)
	return c.JSON(body.Repo)
}

// ---------- 扫描接入（RepoScan P0） ----------

// scanDiskItem 预览行：探查结果 + 注册去重/同名标记。
type scanDiskItem struct {
	gitutil.DiscoveredRepo
	Registered   bool  `json:"registered"`    // 与已注册 repo 同 URL 或同路径
	RegisteredID int64 `json:"registered_id"` // 命中的已注册 repo（跳转/提示用）
	NameConflict bool  `json:"name_conflict"` // 与已注册 repo 同名（无唯一约束，仅警示可改名）
	Duplicate    bool  `json:"duplicate"`     // 本次结果内部重复（同 URL/路径）
}

// handleScanDisk 目录探查：body {path, recursive}，只读预览目录本身或子目录中
// 的项目目录（.git 或 go.mod/package.json/pom.xml/build.gradle/uv.lock 等构建
// 标志；路径以服务端视角为准，支持 ~）。recursive=true 递归最多 3 层（检测到
// 项目即不再下钻，跳过 node_modules 等）。不落库，导入复用 POST /repos。
func (s *Server) handleScanDisk(c *fiber.Ctx) error {
	if _, err := s.requireAnyProject(c, "entity:write"); err != nil {
		return err
	}
	var body struct {
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	root, err := gitutil.ExpandPath(body.Path)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "directory path")
	}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "directory not found, check the path")
		}
		return errcode.FailWrap(c, err, errcode.VALIDATION_INVALID_PARAM, "directory not accessible: "+err.Error())
	}
	if !info.IsDir() {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "path is not a directory")
	}
	maxDepth := 1
	if body.Recursive {
		maxDepth = 3
	}
	found, err := gitutil.DiscoverRepos(root, maxDepth)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.VALIDATION_INVALID_PARAM, "directory not readable: "+err.Error())
	}
	items, err := s.markScanItems(found)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"root": root, "items": items})
}

// handleFSBrowse 目录浏览器（Browse 按钮）：列出 path 下的一级子目录（只目录
// 不透出文件内容），供前端 FolderPicker 做系统级目录选择。path 空 = 用户 home，
// 并附快捷根（主目录/Desktop/Documents/Downloads，存在才返回）。
func (s *Server) handleFSBrowse(c *fiber.Ctx) error {
	if _, err := s.requireAnyProject(c, "entity:write"); err != nil {
		return err
	}
	raw := strings.TrimSpace(c.Query("path"))
	if raw == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		type fsRoot struct {
			Name string `json:"name"`
			Path string `json:"path"`
		}
		roots := []fsRoot{{Name: "主目录", Path: home}}
		for _, n := range []string{"Desktop", "Documents", "Downloads"} {
			p := filepath.Join(home, n)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				roots = append(roots, fsRoot{Name: n, Path: p})
			}
		}
		return c.JSON(fiber.Map{"path": home, "parent": "", "dirs": listSubDirs(home), "home": home, "roots": roots})
	}
	root, err := gitutil.ExpandPath(raw)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "directory path")
	}
	info, err := os.Stat(root)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "directory not found or inaccessible")
	}
	if !info.IsDir() {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "path is not a directory")
	}
	parent := filepath.Dir(root)
	if parent == root { // 根目录无上级
		parent = ""
	}
	return c.JSON(fiber.Map{"path": root, "parent": parent, "dirs": listSubDirs(root), "home": ""})
}

// listSubDirs 列一级子目录（含 symlink→目录），按文件名序。
func listSubDirs(root string) []fiber.Map {
	entries, err := os.ReadDir(root)
	if err != nil {
		return []fiber.Map{}
	}
	dirs := []fiber.Map{}
	for _, e := range entries {
		if !e.IsDir() {
			// symlink 到目录：DirEntry.IsDir 为 false，跟随链接再判定一次
			if e.Type()&os.ModeSymlink == 0 {
				continue
			}
			if st, err := os.Stat(filepath.Join(root, e.Name())); err != nil || !st.IsDir() {
				continue
			}
		}
		dirs = append(dirs, fiber.Map{"name": e.Name(), "path": filepath.Join(root, e.Name())})
	}
	return dirs
}

// markScanItems 与库内 repo 做去重标记（双轨：有 remote → URL 归一匹配；
// 无 remote → 本地路径归一匹配，同时比对已注册 repo 的 URL 与 LocalPath），
// 另标同名冲突与本次结果内部重复。纯逻辑，便于直测。
func (s *Server) markScanItems(found []gitutil.DiscoveredRepo) ([]scanDiskItem, error) {
	repos, err := s.St.ListRepos(0)
	if err != nil {
		return nil, err
	}
	urlMap := map[string]int64{}  // 归一 remote URL → repo id
	pathMap := map[string]int64{} // 归一本地路径 → repo id
	names := map[string]bool{}
	for _, r := range repos {
		if gitutil.IsRemoteURL(r.URL) {
			urlMap[gitutil.NormalizeRemote(r.URL)] = r.ID
		} else {
			pathMap[gitutil.NormalizeLocalPath(r.URL)] = r.ID
		}
		if r.LocalPath != "" {
			pathMap[gitutil.NormalizeLocalPath(r.LocalPath)] = r.ID
		}
		names[r.Name] = true
	}
	items := make([]scanDiskItem, 0, len(found))
	seenURL := map[string]bool{}
	seenPath := map[string]bool{}
	for _, f := range found {
		it := scanDiskItem{DiscoveredRepo: f}
		if f.RemoteURL != "" {
			if id, ok := urlMap[gitutil.NormalizeRemote(f.RemoteURL)]; ok {
				it.Registered, it.RegisteredID = true, id
			}
		}
		if !it.Registered {
			if id, ok := pathMap[gitutil.NormalizeLocalPath(f.Path)]; ok {
				it.Registered, it.RegisteredID = true, id
			}
		}
		if !it.Registered {
			it.Duplicate = seenPath[gitutil.NormalizeLocalPath(f.Path)]
			if f.RemoteURL != "" && seenURL[gitutil.NormalizeRemote(f.RemoteURL)] {
				it.Duplicate = true
			}
		}
		it.NameConflict = names[f.Name] && !it.Registered
		seenURL[gitutil.NormalizeRemote(f.RemoteURL)] = true
		seenPath[gitutil.NormalizeLocalPath(f.Path)] = true
		items = append(items, it)
	}
	return items, nil
}

func (s *Server) handleUpdateRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	var body struct {
		model.Repo
		Token string `json:"token"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	body.Repo.ID = id
	tokenEnc := ""
	if body.Token != "" {
		tokenEnc, err = s.Vault.Encrypt(body.Token)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	if err := s.St.UpdateRepo(&body.Repo, tokenEnc); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.update", "repo", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("repo", id)
	s.St.Audit(u.ID, u.Name, "repo.delete", "repo", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleRepoGroups 列出 repo 关联的 Knot 分组 ID（ADR 0003）。
func (s *Server) handleRepoGroups(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	return c.JSON(fiber.Map{"groupIds": s.St.ListRepoGroups(id)})
}

// handleSetRepoGroups 全量替换 repo 的分组关联（body {groupIds:[...]}，空数组清空；
// 校验分组真实存在；权限同 repo 更新 entity:write）。
func (s *Server) handleSetRepoGroups(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "entity:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		GroupIDs []uint `json:"groupIds"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	// 去重后校验：所有分组 ID 必须存在于 knot_groups（knot 表未建时非空列表直接拒绝）。
	seen := map[uint]bool{}
	uniq := make([]uint, 0, len(body.GroupIDs))
	for _, gid := range body.GroupIDs {
		if !seen[gid] {
			seen[gid] = true
			uniq = append(uniq, gid)
		}
	}
	if n := knotapi.CountGroupsByIDs(s.St.DB(), uniq); len(uniq) > 0 && n != int64(len(uniq)) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "contains unknown group ID")
	}
	if err := s.St.SetRepoGroups(id, uniq); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.groups.set", "repo", id, fmt.Sprintf("group_ids=%v", uniq))
	s.touchGraph() // 关联变化影响图谱 PROVIDES/REFERENCES 边
	return c.JSON(fiber.Map{"ok": true})
}

// handleRepoGroupLinks 全量挂靠映射（设置页反查 groupId→repos；读侧同 handleRepoGroups
// 走 api 组的 feature:read，handler 内不加 require）。
func (s *Server) handleRepoGroupLinks(c *fiber.Ctx) error {
	links := s.St.ListRepoGroupLinks()
	// 预分配非 nil 切片，空表序列化为 [] 而非 null
	out := make([]fiber.Map, 0, len(links))
	for _, l := range links {
		out = append(out, fiber.Map{"repo_id": l.RepoID, "group_id": l.GroupID})
	}
	return c.JSON(out)
}

// repoLocalPath 解析 repo 的本地路径：本地路径 repo 直接用（LocalPath 已有
// 优先）；远程 git 地址无视 DB LocalPath 始终 CloneOrPull 到 DataDir/repos/<id>
// 并回写——首次克隆回写的 LocalPath 若短路复用，SenseRepo/下发感知的基线将
// 永不更新（force 语义：每次感知都先拉取远端最新）。
func (s *Server) repoLocalPath(repo *model.Repo) (string, error) {
	if !gitutil.IsRemoteURL(repo.URL) {
		if repo.LocalPath != "" {
			return repo.LocalPath, nil
		}
		return repo.URL, nil
	}
	dir := filepath.Join(s.DataDir, "repos", fmt.Sprintf("%d", repo.ID))
	token, err := s.Vault.Decrypt(repo.TokenEnc)
	if err != nil {
		return "", err
	}
	if err := gitutil.CloneOrPull(dir, repo.URL, token); err != nil {
		return "", err
	}
	if err := s.St.UpdateRepoLocalPath(repo.ID, dir); err != nil {
		return "", err
	}
	return dir, nil
}

// repoRoot 按 repoID 解析本地工作副本根——MCP 工具（mcpserver.go）与文件 API
// 的统一入口，与 SenseRepo 共用 repoLocalPath 同一套规则（单一事实来源：
// 本地 repo 直用 LocalPath/URL；远程 repo CloneOrPull 到 DataDir/repos/<id>
// 并回写），避免各调用点自行拼 DataDir 路径造成漂移。
func (s *Server) repoRoot(repoID int64) (string, error) {
	repo, err := s.St.GetRepo(repoID)
	if err != nil {
		return "", err
	}
	return s.repoLocalPath(repo)
}

// repoSenseSkip 判定本轮感知是否可跳过（A2-2 HEAD 增量）：远端 HEAD 与本地
// 记录一致且已有文件索引时无需重建；force 恒不跳过。纯函数，便于单测。
func repoSenseSkip(force bool, head, lastHead string, indexedFiles int) bool {
	return !force && head != "" && head == lastHead && indexedFiles > 0
}

// SenseRepo 感知一个代码库：确保本地副本 → 文件索引（内容哈希）→ KB 四件套 → HEAD 记录 → 向量索引。
// HEAD 未变化且已有索引时可跳过（增量）。返回统计信息。
func (s *Server) SenseRepo(repoID int64, force bool) (map[string]any, error) {
	repo, err := s.St.GetRepo(repoID)
	if err != nil {
		return nil, err
	}
	root, err := s.repoLocalPath(repo)
	if err != nil {
		return nil, err
	}
	if root == "" {
		return nil, errors.New("repo path is empty")
	}
	head, _ := gitutil.HeadHash(root)
	if files, _ := s.St.ListRepoFiles(repoID); repoSenseSkip(force, head, repo.LastHead, len(files)) {
		return map[string]any{"files": len(files), "head": head, "incremental": true, "skipped": true}, nil
	}
	files := []model.RepoFile{}
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			base := d.Name()
			if base == ".git" || base == "node_modules" || base == "vendor" || base == "dist" || strings.HasPrefix(base, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if len(files) >= 5000 {
			return io.EOF
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		h := sha256.New()
		if info.Size() < 2<<20 {
			if b, err := os.ReadFile(path); err == nil {
				h.Write(b)
			} else {
				h.Write([]byte(rel))
			}
		} else {
			h.Write([]byte(rel))
		}
		files = append(files, model.RepoFile{
			RepoID: repoID, Path: filepath.ToSlash(rel), Size: info.Size(),
			ContentHash: fmt.Sprintf("%x", h.Sum(nil)[:8]),
		})
		return nil
	})
	if err != nil && err != io.EOF {
		return nil, err
	}
	if err := s.St.ReplaceRepoFiles(repoID, files); err != nil {
		return nil, err
	}
	// KB 四件套 + 向量索引。
	kb := sense.KBDocs(repo, files)
	for kind, content := range kb {
		if err := s.St.SaveKBDoc(repoID, kind, content); err != nil {
			return nil, err
		}
		s.St.IndexEntity(store.ChunkSource{EntityType: "kb", EntityID: int64(fnvHash(repoID, kind)),
			Title: fmt.Sprintf("KB %s: %s", kind, repo.Name), Text: content})
	}
	var sb strings.Builder
	for i, f := range files {
		if i >= 200 {
			break
		}
		sb.WriteString(f.Path + "\n")
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "repo", EntityID: repoID,
		Title: "代码库 " + repo.Name,
		Text:  repo.Name + "\n" + repo.Description + "\n文件索引：\n" + sb.String()})
	if head != "" {
		_ = s.St.UpdateRepoHead(repoID, head)
	}
	return map[string]any{"files": len(files), "head": head, "incremental": repo.LastHead != ""}, nil
}

func fnvHash(a int64, b string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(fmt.Sprintf("%d:%s", a, b)))
	return int64(h.Sum64() % (1 << 62))
}

// handleScanRepo 感知代码库（A2 + M1：注册后产出文件索引与 KB，HEAD 变化增量更新）。
func (s *Server) handleScanRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	var body struct {
		Force bool `json:"force"`
	}
	_ = c.BodyParser(&body)
	result, err := s.SenseRepo(id, body.Force)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.scan", "repo", id, fmt.Sprintf("%v", result))
	s.touchGraph()
	return c.JSON(result)
}

// handlePerceiveRepo 入队一次 AI 感知（Task 8）：kinds 非空且为
// enum/database/redis_key 子集（去重），同 repo 已有 queued/running → 409，
// 成功 202 {task_id}。任务由 Task 9 接线的 perception 消费者执行。
func (s *Server) handlePerceiveRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	var body struct {
		Kinds []string `json:"kinds"`
	}
	if err := c.BodyParser(&body); err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_BODY, err)
	}
	seen := make(map[string]bool, len(body.Kinds))
	kinds := make([]string, 0, len(body.Kinds))
	for _, k := range body.Kinds {
		switch k {
		case string(store.DesignKindEnum), string(store.DesignKindDatabase), string(store.DesignKindRedisKey):
		default:
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "unknown perception kind: "+k)
		}
		if !seen[k] {
			seen[k] = true
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kinds must not be empty")
	}
	taskID, err := s.St.EnqueuePerception(id, kinds)
	if err != nil {
		// 挂 PERCEPTION_RUNNING 码（cause 保留）；分支删除留待 P1 全量迁移。
		if errors.Is(err, store.ErrPerceptionRunning) {
			return errcode.FailWrap(c, err, errcode.PERCEPTION_RUNNING)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.perceive", "repo", id, fmt.Sprintf("task=%d kinds=%v", taskID, kinds))
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"task_id": taskID})
}

// handleLatestPerception 读侧（Task 9 路由 / Task 10 UI 轮询）：repo 最近
// 一次感知任务；无任务 404。
func (s *Server) handleLatestPerception(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	task, err := s.St.LatestPerception(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.PERCEPTION_NOT_FOUND)
	}
	return c.JSON(task)
}

func (s *Server) handleRepoFiles(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListRepoFiles(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleRepoFile 单文件内容读取（UI 文件查看器）：?path= 为仓库内相对路径，
// 全文件模式（零 LineWindow；1MB–10MB 截断为前 1MB 置 truncated）。与 MCP 的
// sentia_repo_read_file 复用同一 repoRoot + sense.ReadRepoFile。错误映射：
// 穿越/repo 不存在→404、二进制→415、超 10MB→413、缺 path→400。
func (s *Server) handleRepoFile(c *fiber.Ctx) error {
	relPath := c.Query("path")
	if relPath == "" {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "path")
	}
	id, _ := idParam(c, "id")
	root, err := s.repoRoot(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	fc, err := sense.ReadRepoFile(root, relPath, sense.LineWindow{})
	if err != nil {
		switch {
		case errors.Is(err, sense.ErrTraversal):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_PATH_TRAVERSAL)
		case errors.Is(err, sense.ErrBinary):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_BINARY)
		case errors.Is(err, sense.ErrTooLarge):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_TOO_LARGE)
		case os.IsNotExist(err):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_NOT_FOUND)
		default:
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	return c.JSON(fc)
}

func (s *Server) handleKBDocs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListKBDocs(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleGenKB(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	result, err := s.SenseRepo(id, true)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.sense", "repo", id, fmt.Sprintf("%v", result))
	list, _ := s.St.ListKBDocs(id)
	return c.JSON(list)
}

// ---------- A4 数据库 ----------

func (s *Server) handleDatabases(c *fiber.Ctx) error {
	list, err := s.St.ListDatabases()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateDatabase(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var body struct {
		model.Database
		DSN string `json:"dsn"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// 数据源挂 repo：经叠加授权时限定 repo 所属项目
	if !s.St.Allowed(u, "entity:write") {
		if _, err := s.requireProject(c, "entity:write", s.projectOfRepo(body.RepoID)); err != nil {
			return err
		}
	}
	if strings.TrimSpace(body.Name) == "" {
		return bodyErr(c, errors.New("database name must not be empty"))
	}
	if body.RepoID == 0 {
		return bodyErr(c, errors.New("must select an owning repo"))
	}
	dsnEnc, err := s.Vault.Encrypt(body.DSN)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if err := s.St.CreateDatabase(&body.Database, dsnEnc); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "database.create", "database", body.Database.ID, body.Name)
	s.touchGraph()
	// D4：数据库属敏感物料，检索限运维/架构/admin。
	s.St.IndexEntity(store.ChunkSource{
		EntityType: "database", EntityID: body.Database.ID,
		Title:      "数据库 " + body.Name,
		Text:       fmt.Sprintf("数据库 %s（%s），所属代码库 ID %d", body.Name, body.Database.DBType, body.RepoID),
		AllowedRoles: []string{"operations", "architect", "admin"},
	})
	return c.JSON(body.Database)
}

func (s *Server) handleDeleteDatabase(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfDatabase(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteDatabase(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "database.delete", "database", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSnapshot(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfDatabase(id))
	if err != nil {
		return err
	}
	dbType, err := s.St.DatabaseType(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.SNAPSHOT_NOT_FOUND)
	}
	dsnEnc, err := s.St.DatabaseDSNEnc(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.SNAPSHOT_NOT_FOUND)
	}
	dsn, err := s.Vault.Decrypt(dsnEnc)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	snap, err := ddl.SnapshotDB(dbType, dsn)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	ver, diffJSON, err := s.St.SaveSnapshot(id, snap)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "database.snapshot", "database", id, fmt.Sprintf("version=%d", ver))
	return c.JSON(fiber.Map{"version": ver, "diff": json.RawMessage(diffJSON)})
}

func (s *Server) handleSnapshots(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListSnapshots(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleDiffs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListDiffs(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleRedisKeys(c *fiber.Ctx) error {
	repoID, _ := strconv.ParseInt(c.Query("repo_id"), 10, 64)
	list, err := s.St.ListRedisKeys(repoID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateRedisKey(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var k model.RedisKeyDesign
	if err := c.BodyParser(&k); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.CreateRedisKey(&k); err != nil {
		return bodyErr(c, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "redis_key", EntityID: k.ID,
		Title: "Redis key " + k.KeyPattern,
		Text: fmt.Sprintf("key=%s ttl=%s value=%s 序列化=%s 场景=%s feature_id=%d", k.KeyPattern, k.TTL, k.ValueStruct, k.Serialization, k.Scenario, k.FeatureID)})
	s.St.Audit(u.ID, u.Name, "rediskey.create", "redis_key", k.ID, k.KeyPattern)
	s.touchGraph()
	return c.JSON(k)
}

func (s *Server) handleDeleteRedisKey(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if err := s.St.DeleteRedisKey(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("redis_key", id)
	s.St.Audit(u.ID, u.Name, "rediskey.delete", "redis_key", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- 设计物料 v2（Task 6：enum / database 设计 CRUD + confirm/reject） ----------

// mountDesignRoutes 一套 handler 经 kind 参数分派两张表。
func (s *Server) mountDesignRoutes(api fiber.Router, prefix string, kind store.DesignKind) {
	api.Get(prefix, s.handleListDesigns(kind))
	api.Post(prefix, s.handleCreateDesign(kind))
	api.Get(prefix+"/:id", s.handleGetDesign(kind))
	api.Put(prefix+"/:id", s.handleUpdateDesign(kind))
	api.Delete(prefix+"/:id", s.handleDeleteDesign(kind))
	api.Post(prefix+"/:id/confirm", s.handleConfirmDesign(kind))
	api.Post(prefix+"/:id/reject", s.handleRejectDesign(kind))
}

// parseDesignBody 按 kind 解析创建/更新请求体（enum/database 两形状），
// 返回行指针（store 方法入参）与 repo 归属、自然键名（校验/审计用）。
func parseDesignBody(kind store.DesignKind, c *fiber.Ctx) (row any, repoID int64, name string, err error) {
	switch kind {
	case store.DesignKindEnum:
		var r model.EnumDesign
		if err = c.BodyParser(&r); err != nil {
			return
		}
		row, repoID, name = &r, r.RepoID, r.Code
	case store.DesignKindDatabase:
		var r model.DatabaseDesign
		if err = c.BodyParser(&r); err != nil {
			return
		}
		row, repoID, name = &r, r.RepoID, r.Name
	default:
		err = fmt.Errorf("unknown design kind %q", string(kind))
	}
	return
}

// designRowRef 行摘要：审计 detail 名 + 写路径项目反查用 RepoID。
func designRowRef(row any) (name string, repoID int64) {
	switch r := row.(type) {
	case *model.EnumDesign:
		return r.Code, r.RepoID
	case *model.DatabaseDesign:
		return r.Name, r.RepoID
	}
	return "", 0
}

// designEntityType 审计/图谱实体名（与表名一致）。
func designEntityType(kind store.DesignKind) string {
	switch kind {
	case store.DesignKindEnum:
		return "enum_design"
	case store.DesignKindDatabase:
		return "database_design"
	}
	return string(kind)
}

// isUniqueViolation SQLite 唯一约束冲突判定（设计自然键重复 → 409）。
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// getDesignOr404 按 kind+id 取设计行；缺失/库错时写响应并返回 nil。
func (s *Server) getDesignOr404(c *fiber.Ctx, kind store.DesignKind, id int64) any {
	row, err := s.St.GetDesign(kind, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			_ = errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		} else {
			_ = errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return nil
	}
	return row
}

// handleListDesigns 列表（?repo_id= 过滤）；读侧仅登录 + feature:read。
func (s *Server) handleListDesigns(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		repoID, _ := strconv.ParseInt(c.Query("repo_id"), 10, 64)
		list, err := s.St.ListDesigns(kind, repoID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return c.JSON(list)
	}
}

// handleGetDesign 单个设计；缺失 404。
func (s *Server) handleGetDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, err := idParam(c, "id")
		if err != nil {
			return bodyErr(c, err)
		}
		row := s.getDesignOr404(c, kind, id)
		if row == nil {
			return nil
		}
		return c.JSON(row)
	}
}

// handleCreateDesign 人工新建设计（默认 confirmed/manual）：全局 entity:write，
// 经项目叠加放行时限定 repo 所属项目；自然键冲突 409。
func (s *Server) handleCreateDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		u, err := s.require(c, "entity:write")
		if err != nil {
			return err
		}
		row, repoID, name, err := parseDesignBody(kind, c)
		if err != nil {
			return bodyErr(c, err)
		}
		if repoID == 0 {
			return bodyErr(c, errors.New("must select an owning repo"))
		}
		if strings.TrimSpace(name) == "" {
			return bodyErr(c, errors.New("name must not be empty"))
		}
		// 数据源创建同款：叠加授权时限定 repo 所属项目
		if !s.St.Allowed(u, "entity:write") {
			if _, err := s.requireProject(c, "entity:write", s.projectOfRepo(repoID)); err != nil {
				return err
			}
		}
		if err := s.St.CreateDesign(kind, row); err != nil {
			if isUniqueViolation(err) {
				return errcode.FailWrap(c, err, errcode.DESIGN_DUPLICATE_KEY)
			}
			return bodyErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "design.create", designEntityType(kind), designRowID(row), name)
		s.touchGraph() // 人工录入即 confirmed：DEFINES 边随重建落图
		return c.JSON(row)
	}
}

// handleUpdateDesign 更新内容字段（状态/来源不动，走 confirm/reject）。
func (s *Server) handleUpdateDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		row, newRepoID, _, err := parseDesignBody(kind, c)
		if err != nil {
			return bodyErr(c, err)
		}
		// repo 归属不可经 PUT 变更：授权按当前 repo 的项目判定，放行换库会把
		// 写落到未授权项目（项目叠加写手搬库到无权项目）。同值整行提交不受影响。
		if _, curRepoID := designRowRef(cur); newRepoID != curRepoID {
			return bodyErr(c, errors.New("changing the owning repo is not allowed"))
		}
		switch r := row.(type) {
		case *model.EnumDesign:
			r.ID = id
		case *model.DatabaseDesign:
			r.ID = id
		}
		if err := s.St.UpdateDesign(kind, row); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
			}
			if isUniqueViolation(err) {
				return errcode.FailWrap(c, err, errcode.DESIGN_DUPLICATE_KEY)
			}
			return bodyErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "design.update", designEntityType(kind), id, "")
		s.touchGraph() // 名称变化联动图谱节点名
		return c.JSON(fiber.Map{"ok": true})
	}
}

// handleDeleteDesign 删除设计。Task-5 DeleteDesign 对缺失 id 静默返回 nil，
// 这里先 GetDesign 预检：缺失 → 404（与其余 CRUD 错误映射一致，且项目
// 反查本就需要该行）。
func (s *Server) handleDeleteDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		if err := s.St.DeleteDesign(kind, id); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		s.St.Audit(u.ID, u.Name, "design.delete", designEntityType(kind), id, "")
		s.touchGraph() // 已确认设计的 DEFINES 边随重建移除
		return c.JSON(fiber.Map{"ok": true})
	}
}

// handleConfirmDesign 草稿定稿：DEFINES(repo→design) 边随重建落图（幂等）。
func (s *Server) handleConfirmDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		if err := s.St.ConfirmDesign(kind, id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
			}
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		name, _ := designRowRef(cur)
		s.St.Audit(u.ID, u.Name, "design.confirm", designEntityType(kind), id, name)
		s.touchGraph()
		return c.JSON(fiber.Map{"ok": true})
	}
}

// handleRejectDesign 驳回 = 删行（草稿废弃或已确认设计回退），
// DEFINES 边随重建移除；缺失 → 404。
func (s *Server) handleRejectDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		if err := s.St.DeleteDesign(kind, id); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		name, _ := designRowRef(cur)
		s.St.Audit(u.ID, u.Name, "design.reject", designEntityType(kind), id, name)
		s.touchGraph()
		return c.JSON(fiber.Map{"ok": true})
	}
}

// designRowID 行主键（审计 entity_id 用）。
func designRowID(row any) int64 {
	switch r := row.(type) {
	case *model.EnumDesign:
		return r.ID
	case *model.DatabaseDesign:
		return r.ID
	}
	return 0
}

// ---------- A5 测试用例 ----------

// handleTestCases 取用例列表；?feature_id= / ?project_id= 过滤（规格 §4.1）。
func (s *Server) handleTestCases(c *fiber.Ctx) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.TestCase{}
	if all {
		l, err := s.St.ListTestCases(featureID, q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4：非系统管理员收敛为成员项目合集
			l, _ := s.St.ListTestCases(featureID, id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleCreateTestCase(c *fiber.Ctx) error {
	u, err := s.require(c, "testcase:write")
	if err != nil {
		return err
	}
	var tc model.TestCase
	if err := c.BodyParser(&tc); err != nil {
		return bodyErr(c, err)
	}
	// 用例归属项目复核：经叠加授权时只能建在用例所属 feature 的项目内
	if !s.St.Allowed(u, "testcase:write") {
		if _, err := s.requireProject(c, "testcase:write", s.projectOfFeature(tc.FeatureID)); err != nil {
			return err
		}
	}
	if err := s.St.CreateTestCase(&tc); err != nil {
		return bodyErr(c, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "testcase", EntityID: tc.ID,
		Title: "用例: " + tc.Title, Text: tc.Preconditions + "\n" + tc.Steps + "\n" + tc.Expected})
	s.St.Audit(u.ID, u.Name, "testcase.create", "testcase", tc.ID, tc.Title)
	s.touchGraph()
	return c.JSON(tc)
}

func (s *Server) handleUpdateTestCase(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "testcase:write", s.projectOfTestCase(id))
	if err != nil {
		return err
	}
	var tc model.TestCase
	if err := c.BodyParser(&tc); err != nil {
		return bodyErr(c, err)
	}
	tc.ID = id
	if err := s.St.UpdateTestCase(&tc); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "testcase.update", "testcase", id, fmt.Sprintf("result=%s", tc.Result))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteTestCase(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "testcase:write", s.projectOfTestCase(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteTestCase(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("testcase", id)
	s.St.Audit(u.ID, u.Name, "testcase.delete", "testcase", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A6 模板 ----------

func (s *Server) handleTemplates(c *fiber.Ctx) error {
	list, err := s.St.ListTemplates(c.Query("kind"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateTemplate(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var body struct {
		Name      string `json:"name"`
		Kind      string `json:"kind"`
		Content   string `json:"content"`
		IsDefault bool   `json:"is_default"`
		Rollout   int    `json:"rollout"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Rollout == 0 {
		body.Rollout = 100
	}
	if err := s.St.CreateTemplate(body.Name, body.Kind, body.Content, body.IsDefault, body.Rollout); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "template.create", "template", 0, body.Name)
	return c.JSON(fiber.Map{"ok": true})
}

// handleGetTemplate 单个模板版本查询（A6-2 版本化：按 id 精确取历史版本）。
func (s *Server) handleGetTemplate(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	t, err := s.St.GetTemplate(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.TEMPLATE_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(t)
}

// handleUpdateTemplate 更新模板（A6-2，PUT）：内容变更产生新版本（历史版本
// 不可变，保留可回溯）；内容不变仅更新元数据（name/is_default/rollout，请求
// 未携带的元数据保持现值）。响应回显生效行（内容变更时含新版本号）。
func (s *Server) handleUpdateTemplate(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	// is_default/rollout 用指针区分「未携带」与「显式 false/0」（0=停用灰度是合法值）。
	var body struct {
		Name      string `json:"name"`
		Content   string `json:"content"`
		IsDefault *bool  `json:"is_default"`
		Rollout   *int   `json:"rollout"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	t, err := s.St.UpdateTemplate(id, body.Name, body.Content, body.IsDefault, body.Rollout)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.TEMPLATE_NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	detail := fmt.Sprintf("%s(%s) v%d", t.Name, t.Kind, t.Version)
	if body.Content != "" {
		detail += " 内容变更→新版本"
	}
	s.St.Audit(u.ID, u.Name, "template.update", "template", t.ID, detail)
	return c.JSON(t)
}

// ---------- A8 周期 ----------

func (s *Server) handleSprints(c *fiber.Ctx) error {
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.Sprint{}
	if all {
		l, err := s.St.ListSprints(q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4：非系统管理员收敛为成员项目合集
			l, _ := s.St.ListSprints(id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleCreateSprint(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	var sp model.Sprint
	if err := c.BodyParser(&sp); err != nil {
		return bodyErr(c, err)
	}
	if !s.St.Allowed(u, "feature:write") {
		if _, err := s.requireProject(c, "feature:write", sp.ProjectID); err != nil {
			return err
		}
	}
	if err := s.St.CreateSprint(&sp); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "sprint.create", "sprint", sp.ID, sp.Name)
	s.touchGraph()
	return c.JSON(sp)
}

func (s *Server) handleDeleteSprint(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfSprint(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteSprint(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sprint.delete", "sprint", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A9 feature ----------

func (s *Server) handleFeatures(c *fiber.Ctx) error {
	if sid, _ := strconv.ParseInt(c.Query("sprint_id"), 10, 64); sid > 0 {
		list, err := s.St.ListFeaturesBySprint(sid)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return c.JSON(list)
	}
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.Feature{}
	if all {
		l, err := s.St.ListFeatures(q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4：非系统管理员收敛为成员项目合集
			l, _ := s.St.ListFeatures(id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleGetFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	feat, err := s.St.GetFeature(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	return c.JSON(feat)
}

func (s *Server) handleCreateFeature(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	var f model.Feature
	if err := c.BodyParser(&f); err != nil {
		return bodyErr(c, err)
	}
	// 项目归属复核：非全局授权（经叠加）时只能建在自己成员项目内
	if !s.St.Allowed(u, "feature:write") {
		if _, err := s.requireProject(c, "feature:write", f.ProjectID); err != nil {
			return err
		}
	}
	f.CreatedBy = u.Name
	if err := s.St.CreateFeature(&f); err != nil {
		return bodyErr(c, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: f.ID,
		Title: "Feature: " + f.Title, Text: f.Title + "\n" + f.Description})
	s.St.Audit(u.ID, u.Name, "feature.create", "feature", f.ID, f.Title)
	s.touchGraph()
	return c.JSON(f)
}

func (s *Server) handleUpdateFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	var f model.Feature
	if err := c.BodyParser(&f); err != nil {
		return bodyErr(c, err)
	}
	f.ID = id
	if err := s.St.UpdateFeature(&f); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: f.ID,
		Title: "Feature: " + f.Title, Text: f.Title + "\n" + f.Description})
	s.St.Audit(u.ID, u.Name, "feature.update", "feature", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("feature", id)
	s.St.Audit(u.ID, u.Name, "feature.delete", "feature", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleAdvanceFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	var body struct {
		To string `json:"to"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.AdvanceFeature(id, body.To, u.Name, u.ID); err != nil {
		// Coded exit (T7): illegal state transitions surface as 409
		// FEATURE_STATE_INVALID via the sentinel binding (spec 3.2,
		// store/entities.go guard); other errors keep the 400 body exit.
		if errors.Is(err, store.ErrFeatureStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A10 发布 ----------

// handleReleases 取发布单列表；?feature_id= / ?project_id= 过滤（规格 §4.1）。
func (s *Server) handleReleases(c *fiber.Ctx) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.Release{}
	if all {
		l, err := s.St.ListReleases(featureID, q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4：非系统管理员收敛为成员项目合集
			l, _ := s.St.ListReleases(featureID, id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleArchiveRelease(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if err := s.St.ArchiveRelease(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "release.archive", "release", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// finalizeRelease 归档最新发布单（A10），补算代码 diff 摘要，并触发 CI webhook（M4）。
func (s *Server) finalizeRelease(featureID int64) {
	rel, err := s.St.LatestRelease(featureID)
	if err != nil {
		return
	}
	// 代码 diff 摘要：每个挂靠 repo 的最近一次 commit 变化。
	repoIDs, _ := s.St.FeatureRepoIDs(featureID)
	codeDiffs := []map[string]any{}
	for _, rid := range repoIDs {
		repo, err := s.St.GetRepo(rid)
		if err != nil {
			continue
		}
		root := repo.LocalPath
		if root == "" {
			if gitutil.IsRemoteURL(repo.URL) {
				root, _ = s.repoLocalPath(repo)
			} else {
				root = repo.URL
			}
		}
		if root == "" {
			continue
		}
		head, files, err := gitutil.LastCommitDiff(root)
		if err != nil {
			continue
		}
		codeDiffs = append(codeDiffs, map[string]any{
			"repo": repo.Name, "head": head, "files": files,
		})
	}
	var payload map[string]any
	_ = json.Unmarshal([]byte(rel.PayloadJSON), &payload)
	if payload == nil {
		payload = map[string]any{}
	}
	payload["code_diff"] = codeDiffs
	b, _ := json.Marshal(payload)
	_ = s.St.UpdateReleasePayload(rel.ID, string(b))
	_ = s.St.ArchiveRelease(rel.ID)
	s.fireWebhook(rel.ID)
}

// fireWebhook 向 SENTIA_CI_WEBHOOK 投递发布事件（异步，状态落库可重发）。
func (s *Server) fireWebhook(releaseID int64) {
	url := s.St.GetSetting("ci.webhook")
	if url == "" {
		url = os.Getenv("SENTIA_CI_WEBHOOK") // 旧部署兜底
	}
	if url == "" {
		_ = s.St.SetReleaseWebhookStatus(releaseID, "未配置 CI Webhook（设置页配置）")
		return
	}
	var release model.Release
	if err := s.St.DB().First(&release, releaseID).Error; err != nil {
		return
	}
	body, _ := json.Marshal(map[string]any{
		"event":        "release",
		"release_id":   release.ID,
		"version":      release.Version,
		"feature_id":   release.FeatureID,
		"release_note": release.ReleaseNote,
		"payload":      json.RawMessage(release.PayloadJSON),
	})
	go func() {
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Post(url, "application/json", strings.NewReader(string(body)))
		if err != nil {
			_ = s.St.SetReleaseWebhookStatus(releaseID, "failed: "+err.Error())
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			_ = s.St.SetReleaseWebhookStatus(releaseID, fmt.Sprintf("failed: status %d", resp.StatusCode))
			return
		}
		_ = s.St.SetReleaseWebhookStatus(releaseID, "delivered")
	}()
}

func (s *Server) handleResendWebhook(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	s.fireWebhook(id)
	s.St.Audit(u.ID, u.Name, "release.webhook.resend", "release", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A11 探测 ----------

func (s *Server) handleProbes(c *fiber.Ctx) error {
	list, err := s.St.ListProbes()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleRefreshProbes(c *fiber.Ctx) error {
	u := userOf(c)
	results := probe.RunAll(s.probeDisabled())
	if err := s.St.ReplaceProbes(results); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "probe.refresh", "probe", 0, fmt.Sprintf("count=%d", len(results)))
	return c.JSON(fiber.Map{"count": len(results), "results": results})
}

// ---------- B 层 ----------

func (s *Server) handleRequirements(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	list, err := s.St.ListRequirements(fid)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleUpdateRequirement(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	// DR6：需求条目编辑属 PRD 链（prd:write），项目内叠加判定
	u, err := s.requireProject(c, "prd:write", s.projectOfRequirement(id))
	if err != nil {
		return err
	}
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Ambiguity   string `json:"ambiguity"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.UpdateRequirement(id, body.Title, body.Description, body.Ambiguity); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "requirement.update", "requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteRequirement(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfRequirement(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteRequirement(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "requirement.delete", "requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSetReqRepos(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfRequirement(id)) // 挂靠=PRD 链
	if err != nil {
		return err
	}
	var repos []model.RequirementRepo
	if err := c.BodyParser(&repos); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetRequirementRepos(id, repos); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "requirement.repos", "requirement", id, fmt.Sprintf("count=%d", len(repos)))
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- 物料关联 v2（规格 §9.2/§9.3：feature_repos / system_requirements） ----------

// handleFeatureRepos 列出 feature 的 PRD 级微服务声明 repo ID（不含条目级推导）。
func (s *Server) handleFeatureRepos(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	return c.JSON(fiber.Map{"repoIds": s.St.ListFeatureRepos(id)})
}

// handleSetFeatureRepos 全量替换 feature 的 PRD 级声明（body {repoIds:[...]}，
// 空数组清空；校验 repo 存在；权限 feature:write；变更后防抖重建图谱）。
// 幂等：重复提交同一集合结果不变。
func (s *Server) handleSetFeatureRepos(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // 微服务声明=PRD 链
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		RepoIDs []int64 `json:"repoIds"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	// 去重后校验：所有 repo ID 必须真实存在（与 handleSetRepoGroups 校验分组同口径）
	seen := map[int64]bool{}
	uniq := make([]int64, 0, len(body.RepoIDs))
	for _, rid := range body.RepoIDs {
		if !seen[rid] {
			seen[rid] = true
			uniq = append(uniq, rid)
		}
	}
	if n := s.St.CountReposByIDs(uniq); len(uniq) > 0 && n != int64(len(uniq)) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "contains unknown repo ID")
	}
	if err := s.St.SetFeatureRepos(id, uniq); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "feature.repos", "feature", id, fmt.Sprintf("repo_ids=%v", uniq))
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleSystemRequirements 列出 feature 的系统需求（带 repo 名/条目标题投影）。
func (s *Server) handleSystemRequirements(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	list, err := s.St.ListSystemRequirements(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleCreateSystemRequirement 新建系统需求（feature 取路径参数，repo_id 必填）。
func (s *Server) handleCreateSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6：分片属 spec 链
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var sr model.SystemRequirement
	if err := c.BodyParser(&sr); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	if sr.RepoID == 0 {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "repo_id")
	}
	if _, err := s.St.GetRepo(sr.RepoID); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	sr.ID = 0
	sr.FeatureID = id
	sr.CreatedBy = u.Name
	if err := s.St.CreateSystemRequirement(&sr); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.create", "system_requirement", sr.ID, sr.Title)
	s.touchGraph()
	return c.JSON(sr)
}

// handleUpdateSystemRequirement 更新系统需求（改挂 repo / 溯源条目 / 标题 / 描述 / 排序）。
func (s *Server) handleUpdateSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var sr model.SystemRequirement
	if err := c.BodyParser(&sr); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetSystemRequirement(id); err != nil {
		return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
	}
	if sr.RepoID == 0 {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "repo_id")
	}
	if _, err := s.St.GetRepo(sr.RepoID); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	sr.ID = id
	if err := s.St.UpdateSystemRequirement(&sr); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.update", "system_requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleDeleteSystemRequirement 删除单条系统需求。
func (s *Server) handleDeleteSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.DeleteSystemRequirement(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.delete", "system_requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleGenerateDefaultSysReqs 一键默认拆分（规格 §9.3）：feature 的
// requirement_repos 逐行 1:1 展开成系统需求；幂等，只补缺失组合。
func (s *Server) handleGenerateDefaultSysReqs(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	created, err := s.St.GenerateDefaultSystemRequirements(id, u.Name)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.defaults", "feature", id, fmt.Sprintf("created=%d", created))
	s.touchGraph()
	return c.JSON(fiber.Map{"created": created})
}

// handleSprintServices 推导聚合 sprint 的微服务清单（规格 §9.1：经 feature →
// (feature_repos ∪ requirement_repos) → repo 去重，不落表）。
func (s *Server) handleSprintServices(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var cnt int64
	s.St.DB().Model(&model.Sprint{}).Where("id = ?", id).Count(&cnt)
	if cnt == 0 {
		return errcode.Fail(c, errcode.SPRINT_NOT_FOUND)
	}
	list, err := s.St.SprintServices(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// gateRoleAllowed 校验确认人属于该 gate 角色组（或 admin）。
func (s *Server) gateRoleAllowed(u *model.User, role string) bool {
	if u.IsAdmin {
		return true
	}
	groups, _ := s.St.GroupsOf(u.ID)
	for _, g := range groups {
		if g == role {
			return true
		}
	}
	return false
}

func (s *Server) handleStartRun(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(fid))
	if err != nil {
		return err
	}
	var body struct {
		PRDText string `json:"prd_text"`
		// TemplateVersions 显式指定各 kind 用的模板版本（A6-4 workflow 指定版本，
		// 形如 {"spec":{"name":"spec-默认","version":1}}）；未指定的 kind 沿用
		// CreateRun 冻结的当前默认 pin。版本必须真实存在。
		TemplateVersions map[string]model.TplPin `json:"template_versions"`
	}
	_ = c.BodyParser(&body)
	run, err := s.St.CreateRun(fid, 0, u.Name)
	if err != nil {
		return bodyErr(c, err)
	}
	if body.PRDText != "" {
		b, _ := json.Marshal(map[string]string{"prd_text": body.PRDText})
		_ = s.St.SetNodeInput(run.ID, "B1", string(b))
	}
	if len(body.TemplateVersions) > 0 {
		pins := s.St.RunTemplatePins(run.ID) // CreateRun 已冻结默认 pin，此处覆盖指定项
		for kind, pin := range body.TemplateVersions {
			switch kind {
			case "spec", "plan", "testcase", "release":
			default:
				return bodyErr(c, fmt.Errorf("template_versions kind %q invalid (must be spec|plan|testcase|release)", kind))
			}
			if strings.TrimSpace(pin.Name) == "" || pin.Version <= 0 {
				return bodyErr(c, fmt.Errorf("pin for kind %s must contain name and a positive integer version", kind))
			}
			if _, terr := s.St.TemplateByNameVersion(pin.Name, pin.Version); terr != nil {
				return bodyErr(c, fmt.Errorf("template %s@v%d not found (run created, default pin in effect)", pin.Name, pin.Version))
			}
			pins[kind] = pin
		}
		if terr := s.St.SetRunTemplatePins(run.ID, pins); terr != nil {
			return bodyErr(c, terr)
		}
	}
	pinDetail := ""
	if len(body.TemplateVersions) > 0 {
		b, _ := json.Marshal(body.TemplateVersions)
		pinDetail = " template_versions=" + string(b)
	}
	s.St.Audit(u.ID, u.Name, "workflow.start", "workflow_run", run.ID,
		fmt.Sprintf("feature=%d%s", fid, pinDetail))
	s.touchGraph()
	if err := s.Engine.Resume(context.Background(), run.ID); err != nil {
		return c.JSON(fiber.Map{"run_id": run.ID, "warning": err.Error()})
	}
	return c.JSON(fiber.Map{"run_id": run.ID})
}

func (s *Server) handleListRuns(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	list, err := s.St.ListRuns(fid)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleGetRun(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	run, err := s.St.GetRun(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	return c.JSON(run)
}

func (s *Server) handleRunNodes(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListRunNodes(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleGateApprove(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	node := c.Params("node")
	nodeRow, err := s.St.GetNode(rid, node)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	if !s.gateRoleAllowed(u, nodeRow.GateRole) {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, node, nodeRow.GateRole)
	}
	var body struct {
		Comment string `json:"comment"`
	}
	_ = c.BodyParser(&body)
	if err := s.Engine.ConfirmGate(context.Background(), rid, node, body.Comment, u.Name, u.ID); err != nil {
		// Coded exit (T7): gate-state conflicts surface as 409 via the
		// sentinel binding instead of a masked 400 body error.
		if errors.Is(err, store.ErrGateNotWaiting) || errors.Is(err, store.ErrFeatureStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	s.touchGraph()
	if node == "B8" {
		// M4：运维确认后归档 A10 并触发 CI webhook。
		if run, err := s.St.GetRun(rid); err == nil {
			s.finalizeRelease(run.FeatureID)
		}
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleGateReject(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	node := c.Params("node")
	nodeRow, err := s.St.GetNode(rid, node)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	if !s.gateRoleAllowed(u, nodeRow.GateRole) {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, node, nodeRow.GateRole)
	}
	var body struct {
		Comment      string `json:"comment"`
		RejectTarget string `json:"reject_target"`
	}
	// Empty comment is NOT prechecked here (T8 rider, T7 review): it must flow
	// into RejectGate so the store.ErrGateReasonRequired sentinel path produces
	// the coded 400 (GATE_REASON_REQUIRED) below — a handler-level precheck
	// made that branch unreachable.
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// 目标步校验：必须是 B1-B8 中步序早于被驳回节点的节点。分片驳回用扩展
	// 编码（"B4:SR123"，规格 §9.4 c：B4 驳回指定系统需求分片重跑），旧编码
	//（纯节点，如 "B6"）保持兼容。
	target := strings.TrimSpace(strings.ToUpper(body.RejectTarget))
	if target != "" {
		tgtNode, tgtSR := model.ParseRejectTarget(target)
		tn, err := s.St.GetNode(rid, tgtNode)
		if err != nil || tn.Step >= nodeRow.Step {
			return bodyErr(c, errors.New("reject target must be a workflow node before this node (e.g. B6; shard target e.g. B4:SR123)"))
		}
		if tgtSR > 0 {
			run, rerr := s.St.GetRun(rid)
			sr, serr := s.St.GetSystemRequirement(tgtSR)
			if rerr != nil || serr != nil || sr.FeatureID != run.FeatureID {
				return bodyErr(c, fmt.Errorf("reject shard target %s not found or not owned by this feature", target))
			}
		}
	}
	if err := s.Engine.RejectGate(rid, node, body.Comment, target, u.Name, u.ID); err != nil {
		// Coded exit (T7): gate-state conflicts surface as 409; a missing
		// rejection reason keeps 400 but carries GATE_REASON_REQUIRED.
		if errors.Is(err, store.ErrGateNotWaiting) {
			return errcode.Respond(c, err)
		}
		if errors.Is(err, store.ErrGateReasonRequired) {
			return errcode.Fail(c, errcode.GATE_REASON_REQUIRED)
		}
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleBranch(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	node := c.Params("node")
	newID, err := s.St.BranchFromGate(rid, node, u.Name)
	if err != nil {
		// Coded exit (T7, ledger ③): fork guard semantics — a non-forkable
		// node state is a 409 GATE_NOT_WAITING conflict, not a body error.
		// Genuine body errors keep the 400 exit.
		if errors.Is(err, store.ErrGateNotWaiting) {
			return errcode.FailWrap(c, err, errcode.GATE_NOT_WAITING, node)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "workflow.branch", "workflow_run", newID, fmt.Sprintf("from run=%d node=%s", rid, node))
	return c.JSON(fiber.Map{"run_id": newID})
}

func (s *Server) handleResume(c *fiber.Ctx) error {
	_, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	if err := s.Engine.Resume(context.Background(), rid); err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handlePause 主动暂停 workflow run（B-12，与 /resume 对称）：仅
// running/waiting_gate 可暂停（store 条件更新守卫，状态不符 400）；节点状态
// 不动，resume 从原 gate/断点继续。前端接「暂停」按钮。
func (s *Server) handlePause(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	if err := s.St.PauseRun(rid); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
		}
		// Coded exit (T7): pausing a non-pausable run is a 409
		// RUN_STATE_INVALID conflict per spec 3.2 (was a masked 400).
		if errors.Is(err, store.ErrRunStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "workflow.pause", "workflow_run", rid, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleGatesPending 待办 gate 聚合（Dashboard）：全部 status=waiting_gate 的
// 节点 + feature / 挂靠 repo / 等待时长。可见范围按现有权限模型过滤：只展示
// 当前用户所属组可确认的 gate（gate_role 匹配 BuiltinGroups，admin 全见）；
// run 被主动暂停的 gate 不进待办（store 侧过滤）。
func (s *Server) handleGatesPending(c *fiber.Ctx) error {
	u := userOf(c)
	rows, err := s.St.ListPendingGateNodes()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	repoNames := map[int64][]string{} // feature_id → 挂靠 repo 名（同 feature 多 gate 只查一次）
	out := make([]fiber.Map, 0, len(rows))
	for _, g := range rows {
		if u == nil || !s.gateRoleAllowed(u, g.GateRole) {
			continue
		}
		names, ok := repoNames[g.FeatureID]
		if !ok {
			ids, _ := s.St.FeatureRepoIDs(g.FeatureID)
			names = make([]string, 0, len(ids))
			for _, rid := range ids {
				if r, rerr := s.St.GetRepo(rid); rerr == nil {
					names = append(names, r.Name)
				}
			}
			repoNames[g.FeatureID] = names
		}
		out = append(out, fiber.Map{
			"run_id": g.RunID, "node_id": g.NodeID, "step": g.Step, "title": g.Title,
			"gate_role":      g.GateRole,
			"feature_id":     g.FeatureID, "feature_title": g.FeatureTitle,
			"repos":          names,
			"waiting_seconds": int64(time.Since(g.UpdatedAt).Seconds()),
		})
	}
	return c.JSON(out)
}

func (s *Server) handleRerunNode(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	node := c.Params("node")
	// 不预先置 pending：LangGraph 节点函数按状态幂等执行
	// （done 跳过 / waiting_gate 挂起 / 其余重跑），
	// 且 rejected+reject_target 需保持到 Resume 内的回跳重置。
	s.St.Audit(u.ID, u.Name, "workflow.rerun", "workflow_run", rid, node)
	if err := s.Engine.Resume(context.Background(), rid); err != nil {
		return c.JSON(fiber.Map{"ok": true, "warning": err.Error()})
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handleArtifacts 汇总 feature 全部产出物料（spec/plan/报告/用例/发布单）。
// spec/plan 取最新一行（分片时代 = 最新分片行；legacy feature 行为不变）。
func (s *Server) handleArtifacts(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	spec, specVer, specFrozen, _ := s.St.LatestSpec(fid, 0)
	plan, _ := s.St.LatestPlan(fid, 0)
	report, _ := s.St.LatestExplorationReport(fid)
	acceptance, _ := s.St.LatestAcceptanceReport(fid)
	cases, _ := s.St.ListTestCases(fid, 0)
	releases, _ := s.St.ListReleases(fid, 0)
	return c.JSON(fiber.Map{
		"spec": spec, "spec_version": specVer, "spec_frozen": specFrozen,
		"plan": plan, "exploration": report, "acceptance": acceptance, "test_cases": cases, "releases": releases,
	})
}

// ---------- D 层 chatbot ----------

func (s *Server) handleChatSessions(c *fiber.Ctx) error {
	u := userOf(c)
	list, err := s.Bot.ListSessions(u.ID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleNewChatSession(c *fiber.Ctx) error {
	u := userOf(c)
	var body struct {
		Title string `json:"title"`
	}
	_ = c.BodyParser(&body)
	id, err := s.Bot.NewSession(u.ID, body.Title)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"id": id})
}

func (s *Server) handleChatMessages(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.Bot.ListMessages(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleChat SSE 流式问答（prep 非流式，答案流式）。
func (s *Server) handleChat(c *fiber.Ctx) error {
	if _, err := s.require(c, "chat:use"); err != nil {
		return err
	}
	u := userOf(c)
	var body struct {
		SessionID int64  `json:"session_id"`
		Message   string `json:"message"`
	}
	if err := c.BodyParser(&body); err != nil || body.Message == "" {
		return bodyErr(c, errors.New("message must not be empty"))
	}
	if body.SessionID == 0 {
		id, err := s.Bot.NewSession(u.ID, truncateStr(body.Message, 20))
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		body.SessionID = id
	}
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	sessID := body.SessionID
	msg := body.Message
	ctx := context.Background()
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		send := func(ev string, v any) {
			b, _ := json.Marshal(v)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev, b)
			_ = w.Flush()
		}
		send("session", fiber.Map{"session_id": sessID})
		ans, err := s.Bot.StreamAsk(ctx, u, sessID, msg, func(delta string) error {
			send("delta", fiber.Map{"text": delta})
			return nil
		})
		if err != nil {
			// error 事件增 code 字段（additive，错误码规格红线 7）：已挂码
			// 取其码，未挂码兜底 INTERNAL_ERROR；error 文本保持原样。
			// Payload uses a plain map (JSON identical to the errcode.Respond
			// shape); it is an SSE event body, not an HTTP error exit, so it
			// must not go through Respond.
			sseCode := errcode.CodeOf(err)
			if sseCode == "" {
				sseCode = errcode.INTERNAL_ERROR
			}
			send("error", map[string]any{"error": err.Error(), "code": string(sseCode)})
			return
		}
		send("done", ans)
	})
	return nil
}

// ---------- 审计 ----------

func (s *Server) handleAudit(c *fiber.Ctx) error {
	var eid, beforeID int64
	if v := c.Query("entity_id"); v != "" {
		eid, _ = strconv.ParseInt(v, 10, 64)
	}
	// before_id keyset 分页（渐进增强）：取 id 更早的批次，配合前端 300 条
	// cap 客户端分页向后翻页；不传时行为与原端点完全一致。
	if v := c.Query("before_id"); v != "" {
		beforeID, _ = strconv.ParseInt(v, 10, 64)
	}
	list, err := s.St.ListAudit(store.AuditFilter{
		EntityType: c.Query("entity_type"), EntityID: eid, BeforeID: beforeID, Limit: 300,
	})
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// ---------- 启动 ----------

func (s *Server) Run() error {
	// 启动清扫（崩溃恢复）：上一进程硬崩溃残留的 queued/running 感知任务
	// 置 failed——否则 running 行永不收尾，EnqueuePerception 的防重入
	// NOT EXISTS 会 409 封死该 repo。先于消费者启动。
	if n, err := s.St.FailStalePerceptions(); err != nil {
		log.Printf("perception: 启动清扫失败: %v", err)
	} else if n > 0 {
		log.Printf("perception: 启动清扫——%d 条崩溃残留任务已置 failed（进程重启中断）", n)
	}
	// Task 9：接线感知消费者——run = RunPerception（InProcess 连同一 MCP
	// 实例；LLM 未配置/构造失败 → 任务内立刻 failed，不降级）。ctx 随进程
	// 生命周期；模型每任务现构造，设置页改完即生效。Principal 注入系统
	// 主体：写工具（entity:write，规格 §5.1）在 tool ctx 里据此放行。
	consumerCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	perception.StartConsumer(consumerCtx, s.St, func(ctx context.Context, task *model.PerceptionTask) error {
		return perception.RunPerception(ctx, task, perception.Deps{
			St:        s.St,
			MCPServer: s.MCPServer(),
			Principal: store.SystemPrincipal(),
			NewModel: func() (language.ChatModel, error) {
				return perception.NewChatModel(s.St)
			},
		})
	})
	return s.Handler().Listen(s.Addr)
}

func truncateStr(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

var _ = time.Now

// ---------- 打磨增补：PRD 上传 / spec·plan 编辑 / 图谱影响面 ----------

// handleUploadPRD 上传 PRD 文件（multipart pdf/txt/md）或链接，解析为 feature 描述（上传即开工的输入侧）。
func (s *Server) handleUploadPRD(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6：PRD 链专属动作
	if err != nil {
		return err
	}
	feat, err := s.St.GetFeature(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.PRD_NOT_FOUND)
	}
	var text string
	if fh, err := c.FormFile("file"); err == nil && fh != nil {
		f, err := fh.Open()
		if err != nil {
			return bodyErr(c, err)
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 21<<20))
		if err != nil {
			return bodyErr(c, err)
		}
		text, err = prddoc.ExtractFile(fh.Filename, data)
		if err != nil {
			return bodyErr(c, err)
		}
	} else if url := c.FormValue("url"); url != "" {
		text, err = prddoc.FetchURL(url)
		if err != nil {
			return bodyErr(c, err)
		}
	} else {
		return bodyErr(c, errors.New("missing file or url"))
	}
	if len([]rune(text)) > 100000 {
		text = string([]rune(text)[:100000]) + "\n…（已截断）"
	}
	if err := s.St.UpdateFeature(&model.Feature{ID: id, ProjectID: feat.ProjectID, Title: feat.Title, Description: text}); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: id,
		Title: "Feature: " + feat.Title, Text: feat.Title + "\n" + text})
	s.touchGraph()
	s.St.Audit(u.ID, u.Name, "feature.prd.upload", "feature", id, fmt.Sprintf("chars=%d", len(text)))
	return c.JSON(fiber.Map{"chars": len([]rune(text))})
}

// handleSaveSpec 人工修订 spec 并保存新版本（B4 驳回后重跑之外的编辑通道）。
// body.system_requirement_id>0 时写入该分片（version 分片内递增）；缺省写
// legacy feature 级全量文档（NULL 组，行为与分片前一致）。
func (s *Server) handleSaveSpec(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6
	if err != nil {
		return err
	}
	var body struct {
		Content             string `json:"content"`
		SystemRequirementID int64  `json:"system_requirement_id"`
	}
	if err := c.BodyParser(&body); err != nil || body.Content == "" {
		return bodyErr(c, errors.New("content must not be empty"))
	}
	if body.SystemRequirementID > 0 {
		sr, err := s.St.GetSystemRequirement(body.SystemRequirementID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
		}
		if sr.FeatureID != id {
			return bodyErr(c, fmt.Errorf("system requirement %d does not belong to feature %d", body.SystemRequirementID, id))
		}
	}
	ver, err := s.St.SaveSpec(id, body.SystemRequirementID, body.Content, false)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	title := fmt.Sprintf("Spec v%d", ver)
	if body.SystemRequirementID > 0 {
		title = fmt.Sprintf("Spec SR%d v%d", body.SystemRequirementID, ver)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "spec", EntityID: id,
		Title: title, Text: body.Content})
	s.St.Audit(u.ID, u.Name, "spec.update", "feature", id,
		fmt.Sprintf("version=%d system_requirement_id=%d", ver, body.SystemRequirementID))
	return c.JSON(fiber.Map{"version": ver})
}

// handleSavePlan 人工修订 plan 保存新版本（B5 验收：开发可编辑任务与依赖）。
// body.system_requirement_id>0 时写入该分片 plan（对称 B5 分片，规格 §9.4 g）。
func (s *Server) handleSavePlan(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6
	if err != nil {
		return err
	}
	var body struct {
		Content             string `json:"content"`
		SystemRequirementID int64  `json:"system_requirement_id"`
	}
	if err := c.BodyParser(&body); err != nil || body.Content == "" {
		return bodyErr(c, errors.New("content must not be empty"))
	}
	if body.SystemRequirementID > 0 {
		sr, err := s.St.GetSystemRequirement(body.SystemRequirementID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
		}
		if sr.FeatureID != id {
			return bodyErr(c, fmt.Errorf("system requirement %d does not belong to feature %d", body.SystemRequirementID, id))
		}
	}
	ver, err := s.St.SavePlan(id, body.SystemRequirementID, body.Content)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plan.update", "feature", id,
		fmt.Sprintf("version=%d system_requirement_id=%d", ver, body.SystemRequirementID))
	return c.JSON(fiber.Map{"version": ver})
}

// handleListSpecs spec 版本列表（规格 §9.4 b）：?system_requirement_id=N 只取
// 该分片；缺省取全部分片。行内带分片维度字段（system_requirement_id /
// repo_id / repo_name / title），前端按分片分组展示（响应保持平铺列表，
// 对 legacy 消费方为纯增量字段）。
func (s *Server) handleListSpecs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	srID, _ := strconv.ParseInt(c.Query("system_requirement_id"), 10, 64)
	list, err := s.St.ListSpecs(id, srID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleUpdateRelease(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	var body struct {
		ReleaseNote  string `json:"release_note"`
		RollbackNote string `json:"rollback_note"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.UpdateRelease(id, body.ReleaseNote, body.RollbackNote); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "release.update", "release", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleGraphImpact 物料影响面（G1：图查询）。
func (s *Server) handleGraphImpact(c *fiber.Ctx) error {
	if s.G == nil {
		return bodyErr(c, errors.New("graph not enabled"))
	}
	et := c.Query("entity_type")
	eid, _ := strconv.ParseInt(c.Query("entity_id"), 10, 64)
	depth, _ := strconv.Atoi(c.Query("depth"))
	items, err := s.G.Impact(et, eid, depth)
	if err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(items)
}

// ---------- 平台设置与引导 ----------

// handleListSettings 全部已知设置项（密钥脱敏）。任何登录用户可读。
func (s *Server) handleListSettings(c *fiber.Ctx) error {
	return c.JSON(s.St.ListSettings())
}

// handlePutSetting 写入设置（仅管理员）。value 为空删除该项。
func (s *Server) handlePutSetting(c *fiber.Ctx) error {
	u := userOf(c)
	if !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "admin only")
	}
	var body struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := c.BodyParser(&body); err != nil || body.Key == "" {
		return bodyErr(c, errors.New("key must not be empty"))
	}
	if err := s.St.SetSetting(body.Key, body.Value); err != nil {
		return bodyErr(c, err)
	}
	if body.Value == "" {
		s.St.Audit(u.ID, u.Name, "settings.clear", "setting", 0, body.Key)
	} else {
		s.St.Audit(u.ID, u.Name, "settings.update", "setting", 0, body.Key)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handleTestLLM 用当前设置测试 LLM 连通性（仅管理员）。
func (s *Server) handleTestLLM(c *fiber.Ctx) error {
	u := userOf(c)
	if !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "admin only")
	}
	d, ok := s.LLM.(*llm.Dynamic)
	if !ok {
		return bodyErr(c, errors.New("LLM provider does not support dynamic configuration"))
	}
	resp, err := d.TestConnection(context.Background())
	if err != nil {
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	s.St.Audit(u.ID, u.Name, "settings.llm.test", "setting", 0, "ok")
	return c.JSON(fiber.Map{"response": resp})
}

// handleOnboarding 首次使用引导清单：返回各步骤完成状态与入口路由。
func (s *Server) handleOnboarding(c *fiber.Ctx) error {
	var projects, repos, users, features, files int64
	s.St.DB().Model(&model.Project{}).Count(&projects)
	s.St.DB().Model(&model.Repo{}).Count(&repos)
	s.St.DB().Model(&model.User{}).Where("is_admin = 0").Count(&users)
	s.St.DB().Model(&model.Feature{}).Count(&features)
	s.St.DB().Table("repo_files").Distinct("repo_id").Count(&files)
	llmSet := s.St.GetSetting("llm.base") != ""
	webhookSet := s.St.GetSetting("ci.webhook") != ""
	steps := []map[string]any{
		{"key": "llm", "label": "配置 LLM（不配则规则降级，随时可补）", "done": llmSet, "route": "/settings", "optional": true},
		{"key": "project", "label": "创建第一个项目", "done": projects > 0, "route": "/projects"},
		{"key": "repo", "label": "接入代码库并感知索引", "done": repos > 0 && files > 0, "route": "/repos"},
		{"key": "member", "label": "邀请团队成员并分组", "done": users > 0, "route": "/org"},
		{"key": "prd", "label": "上传 PRD 开工（或点「启动 Workflow」）", "done": features > 0, "route": "/features"},
		{"key": "ci", "label": "配置 CI 发布 Webhook", "done": webhookSet, "route": "/settings", "optional": true},
	}
	done := true
	for _, st := range steps {
		if opt, _ := st["optional"].(bool); !opt && !st["done"].(bool) {
			done = false
		}
	}
	return c.JSON(fiber.Map{"done": done, "steps": steps})
}
