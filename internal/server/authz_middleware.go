// authz_middleware.go: declarative authorization at the HTTP boundary.
// The RBAC model stays the one in store.Allowed / AllowedWithProject: the global
// role matrix, the per-project overlay, and mandatory project membership. This
// file only decides WHICH action and WHICH project a route needs, then calls
// requireProject before the handler runs. Denials are typed *errcode.Error and
// reach the app's ErrorHandler, so every response uses the uniform envelope.
//
// Fiber v2 registers group middleware as its own "use" route, so inside a
// middleware c.Route().Path is the group prefix and c.Params() is empty. The
// table therefore matches the request path against route templates itself and
// extracts path params from those templates.
package server

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
)

const (
	authzUserLocal    = "authzUser"
	authzProjectLocal = "authzProjectID"
)

// authzResolver maps a request to a project id. template is the matched route
// template. 0 means unresolvable, which requireProject treats as fail closed
// for non-sysadmins.
type authzResolver func(*Server, *fiber.Ctx, string) int64

// AuthzRule is the permission a route needs before its handler is entered.
// Action empty means the route is authenticated but has no middleware-level
// action gate; the handler keeps its own checks.
type AuthzRule struct {
	Action  string
	Project authzResolver
}

// authzParam reads a named path parameter from the template and the real path.
func authzParam(c *fiber.Ctx, template, name string) int64 {
	tSeg := strings.Split(strings.Trim(template, "/"), "/")
	pSeg := strings.Split(strings.Trim(c.Path(), "/"), "/")
	for i, seg := range tSeg {
		if seg == ":"+name && i < len(pSeg) {
			id, err := strconv.ParseInt(pSeg[i], 10, 64)
			if err != nil {
				return 0
			}
			return id
		}
	}
	return 0
}

// authzProjectParam reads the route param as the project id.
func authzProjectParam(name string) authzResolver {
	return func(_ *Server, c *fiber.Ctx, template string) int64 {
		return authzParam(c, template, name)
	}
}

// authzProjectBody reads a JSON body field as the project id. c.Body() is
// replayable in Fiber v2, so the handler can still call BodyParser afterwards.
func authzProjectBody(key string) authzResolver {
	return func(_ *Server, c *fiber.Ctx, _ string) int64 {
		var body map[string]any
		if err := json.Unmarshal(c.Body(), &body); err != nil {
			return 0
		}
		v, ok := body[key]
		if !ok {
			return 0
		}
		switch n := v.(type) {
		case float64:
			return int64(n)
		case string:
			id, err := strconv.ParseInt(n, 10, 64)
			if err != nil {
				return 0
			}
			return id
		}
		return 0
	}
}

// authzProjectLookup resolves a route param through one of the projectOfX
// helpers in rbac_helpers.go.
func authzProjectLookup(param string, lookup func(*Server, int64) int64) authzResolver {
	return func(s *Server, c *fiber.Ctx, template string) int64 {
		id := authzParam(c, template, param)
		if id == 0 {
			return 0
		}
		return lookup(s, id)
	}
}

var (
	authzFeature = func(s *Server, id int64) int64 { return s.projectOfFeature(id) }
	authzRepo    = func(s *Server, id int64) int64 { return s.projectOfRepo(id) }
	authzRelease = func(s *Server, id int64) int64 { return s.projectOfRelease(id) }
	authzRun     = func(s *Server, id int64) int64 { return s.projectOfRun(id) }
)

// authzRules is keyed by method + route template, e.g.
// "GET /api/features/:id". Actions mirror the requireProject calls in the
// handlers, so the middleware is a pre-check and does not change decisions.
// Routes absent from this table keep their in-handler checks.
var authzRules = map[string]AuthzRule{
	// Project directory and membership. /projects/:id/agent-executor is
	// deliberately absent: the read-side gate exempts it for materials-only
	// project_admin roles, which have no feature:read.
	"GET /api/projects/:id/members": {Action: "feature:read", Project: authzProjectParam("id")},
	"GET /api/projects/:id/who-can": {Action: "feature:read", Project: authzProjectParam("id")},

	// Feature reads and writes.
	"GET /api/features/:id":     {Action: "feature:read", Project: authzProjectLookup("id", authzFeature)},
	"PUT /api/features/:id":     {Action: "feature:write", Project: authzProjectLookup("id", authzFeature)},
	"DELETE /api/features/:id":  {Action: "feature:write", Project: authzProjectLookup("id", authzFeature)},
	"GET /api/features/:id/prd": {Action: "feature:read", Project: authzProjectLookup("id", authzFeature)},

	// Repo material and file workbench.
	"GET /api/repos/:id/files": {Action: "feature:read", Project: authzProjectLookup("id", authzRepo)},
	"GET /api/repos/:id/file":  {Action: "feature:read", Project: authzProjectLookup("id", authzRepo)},
	"PUT /api/repos/:id":       {Action: "material:write", Project: authzProjectLookup("id", authzRepo)},
	"DELETE /api/repos/:id":    {Action: "material:write", Project: authzProjectLookup("id", authzRepo)},

	// Release gate.
	"PUT /api/releases/:id": {Action: "gate:confirm", Project: authzProjectLookup("id", authzRelease)},

	// Workflow gates: all resolve :id as a run.
	"POST /api/runs/:id/nodes/:node/approve": {Action: "gate:confirm", Project: authzProjectLookup("id", authzRun)},
	"POST /api/runs/:id/nodes/:node/reject":  {Action: "gate:confirm", Project: authzProjectLookup("id", authzRun)},
	"POST /api/runs/:id/nodes/:node/assign":  {Action: "gate:confirm", Project: authzProjectLookup("id", authzRun)},
	"POST /api/runs/:id/nodes/:node/branch":  {Action: "gate:confirm", Project: authzProjectLookup("id", authzRun)},
	"POST /api/runs/:id/nodes/:node/rerun":   {Action: "gate:confirm", Project: authzProjectLookup("id", authzRun)},

	// POST /api/kb/bases and /create are deliberately absent: their handlers
	// accept material:write OR the kb:write project overlay, an OR gate that a
	// single middleware action cannot express.

	// Global (no project context) action gates.
	"PUT /api/matrix":          {Action: "matrix:write"},
	"PUT /api/menu-visibility": {Action: "matrix:write"},
	"PUT /api/settings":        {Action: "org:write"},
}

// authzPathMatch reports whether a request path matches a route template.
// Fiber v2 matches case-insensitively and tolerates a trailing slash by
// default, so the comparison is done on the normalized lowercase path.
func authzPathMatch(template, path string) bool {
	path = strings.TrimRight(path, "/")
	path = strings.TrimPrefix(path, "/")
	template = strings.Trim(template, "/")
	tSeg := strings.Split(template, "/")
	pSeg := strings.Split(path, "/")
	if len(tSeg) != len(pSeg) {
		return false
	}
	for i, seg := range tSeg {
		if strings.HasPrefix(seg, ":") || seg == "*" {
			continue
		}
		if !strings.EqualFold(seg, pSeg[i]) {
			return false
		}
	}
	return true
}

// authzRuleFor resolves the rule for the current method and request path.
func authzRuleFor(c *fiber.Ctx) (AuthzRule, string, bool) {
	prefix := c.Method() + " "
	path := c.Path()
	for key, r := range authzRules {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		template := strings.TrimPrefix(key, prefix)
		if authzPathMatch(template, path) {
			return r, template, true
		}
	}
	return AuthzRule{}, "", false
}

// AuthzProjectID exposes the project id resolved by authorizeMiddleware.
func AuthzProjectID(c *fiber.Ctx) int64 {
	v, _ := c.Locals(authzProjectLocal).(int64)
	return v
}

// authorizeMiddleware is the single authorization entry for the /api group.
// It runs after authMiddleware, before the handler. Errors are typed coded
// errors returned to Fiber's ErrorHandler (errcode.Respond), so the response is
// always the uniform envelope: 401 AUTH_UNAUTHENTICATED or 403 PERM_DENIED.
func (s *Server) authorizeMiddleware(c *fiber.Ctx) error {
	// Fiber's group prefix is a raw string match, so this middleware also sees
	// SPA paths like /apis. Keep exactly the authMiddleware surface: only /api,
	// /api/* and the embedded MCP /mcp are authenticated endpoints.
	p := c.Path()
	if p != "/api" && !strings.HasPrefix(p, "/api/") && p != "/mcp" && !strings.HasPrefix(p, "/mcp/") {
		return c.Next()
	}
	u := userOf(c)
	if u == nil {
		return errcode.New(errcode.AUTH_UNAUTHENTICATED)
	}
	rule, template, ok := authzRuleFor(c)
	if !ok || rule.Action == "" {
		return c.Next()
	}
	var projectID int64
	if rule.Project != nil {
		projectID = rule.Project(s, c, template)
	}
	if _, err := s.requireProject(c, rule.Action, projectID); err != nil {
		return err
	}
	c.Locals(authzUserLocal, u)
	c.Locals(authzProjectLocal, projectID)
	return c.Next()
}
