// Package errcode defines the cross-stack error code protocol: a registry of
// stable SCREAMING_SNAKE codes, each bound to a default HTTP status and an
// English message template, plus the Fiber output helpers that act as the
// single error exit for HTTP handlers (spec 2026-11-12-error-code-system).
//
// The package is pure protocol: it must not import any sibling internal
// package (store, sense, server, ...). Sentinel errors owned by other packages
// are attached at server startup via RegisterSentinel, which keeps the
// dependency direction one-way (spec DR3). Sole exception (ADR 0006): the
// logx process-logging facade — a stdlib-only leaf with no knowledge of any
// internal package — is imported for Respond's structured log line.
package errcode

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/logx"
)

// Request correlation (ADR 0006): the server's request-id middleware
// generates a short id per request, echoes it on the response header and
// stashes it in Locals; Respond folds it into the error body and log line.
const (
	// RequestIDHeader is the response header carrying the per-request id
	// ("X-Request-Id", present on ALL responses).
	RequestIDHeader = "X-Request-Id"
	// RequestIDLocal is the fiber Locals key holding the per-request id.
	RequestIDLocal = "requestID"
)

// RequestIDOf returns the request id stashed by the server's request-id
// middleware, or "" when none is installed (bare test apps, direct calls).
func RequestIDOf(c *fiber.Ctx) string {
	v, _ := c.Locals(RequestIDLocal).(string)
	return v
}

// Code is a stable, machine-readable error identifier (SCREAMING_SNAKE).
// The i18n key is derived directly from it: err.<CODE>.
type Code string

// Envelope is the uniform response envelope for the /api surface (user ruling
// 2026-11-17, supersedes ADR 0006 §1's no-envelope verdict). Success bodies
// ride inside Data with Code "OK"; error bodies (Respond below) carry the
// registry code, the English message and a JSON null Data. RequestID rides
// every body the request-id middleware stashed an id for.
type Envelope struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"request_id,omitempty"`
}

// registration is a single registry entry: the default HTTP status and the
// English message template ({placeholder} style) for a code.
type registration struct {
	status   int
	template string
}

// sentinelBinding attaches an external sentinel error to a registered code.
type sentinelBinding struct {
	sentinel error
	code     Code
}

var (
	mu        sync.RWMutex
	registry  = make(map[Code]registration)
	sentinels []sentinelBinding
)

// placeholderRe matches the {name} placeholders used in message templates.
var placeholderRe = regexp.MustCompile(`\{[a-zA-Z_][a-zA-Z0-9_]*\}`)

// Register binds a code to its default HTTP status and English message
// template. It is called from this package's init for every code in the spec
// table; registering the same code twice panics (startup-time validation,
// spec 4.1).
func Register(code Code, status int, msgTemplate string) {
	if code == "" {
		panic("errcode: Register: empty code")
	}
	if status < 100 || status > 599 {
		panic(fmt.Sprintf("errcode: Register: code %s has invalid status %d", code, status))
	}
	if strings.TrimSpace(msgTemplate) == "" {
		panic(fmt.Sprintf("errcode: Register: code %s has empty message template", code))
	}
	mu.Lock()
	defer mu.Unlock()
	if _, dup := registry[code]; dup {
		panic(fmt.Sprintf("errcode: Register: duplicate registration for code %s", code))
	}
	registry[code] = registration{status: status, template: msgTemplate}
}

// RegisterSentinel attaches an existing sentinel error (exported by store,
// sense, ...) to a registered code. Server startup calls this (spec 4.3).
// Re-registering the same sentinel with the same code is a no-op, so multiple
// server instances in tests are safe; binding the same sentinel to a different
// code panics.
func RegisterSentinel(sentinel error, code Code) {
	if sentinel == nil {
		panic(fmt.Sprintf("errcode: RegisterSentinel: nil sentinel for code %s", code))
	}
	mu.Lock()
	defer mu.Unlock()
	if _, ok := registry[code]; !ok {
		panic(fmt.Sprintf("errcode: RegisterSentinel: code %s not registered", code))
	}
	for _, b := range sentinels {
		if b.sentinel == sentinel {
			if b.code != code {
				panic(fmt.Sprintf("errcode: RegisterSentinel: sentinel already bound to code %s, refusing rebinding to %s", b.code, code))
			}
			return
		}
	}
	sentinels = append(sentinels, sentinelBinding{sentinel: sentinel, code: code})
}

// Error is a typed error carrying its code, formatted English message and HTTP
// status. The optional cause is exposed through Unwrap so errors.Is/As keep
// working across wraps (spec DR3).
type Error struct {
	Code    Code
	Message string // English, already formatted
	Status  int
	cause   error // may be nil; exposed via Unwrap
}

// New builds a coded error from the code's registered template, formatted with
// args. Panics when the code is unknown or the arg count does not match the
// template placeholders (programmer error, fail fast).
func New(code Code, args ...any) *Error {
	reg := lookup(code)
	return &Error{
		Code:    code,
		Message: formatTemplate(code, reg.template, args...),
		Status:  reg.status,
	}
}

// Wrap is New plus a preserved cause (errors.Is passthrough). The cause is not
// interpolated automatically; pass it as an arg too when the template has an
// {err} placeholder (e.g. Wrap(err, INTERNAL_ERROR, err)).
func Wrap(err error, code Code, args ...any) *Error {
	e := New(code, args...)
	e.cause = err
	return e
}

// Error renders "CODE: formatted message", e.g.
// "PIPELINE_NOT_FOUND: pipeline not found".
func (e *Error) Error() string {
	return string(e.Code) + ": " + e.Message
}

// Unwrap exposes the cause so errors.Is/As traverse the chain.
func (e *Error) Unwrap() error { return e.cause }

// Of returns the first *Error in err's chain, or nil when the error carries no
// code (errors.As wrapper).
func Of(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}

// CodeOf resolves the code attached to err: typed *Error first, then the
// sentinel table (errors.Is). Returns "" when err carries no code.
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	if e := Of(err); e != nil {
		return e.Code
	}
	mu.RLock()
	defer mu.RUnlock()
	for _, b := range sentinels {
		if errors.Is(err, b.sentinel) {
			return b.code
		}
	}
	return ""
}

// HTTPStatus returns the registered status for err's code; 500 when err
// carries no code.
func HTTPStatus(err error) int {
	if err == nil {
		return 500
	}
	if e := Of(err); e != nil && e.Status != 0 {
		return e.Status
	}
	code := CodeOf(err)
	if code == "" {
		return 500
	}
	mu.RLock()
	defer mu.RUnlock()
	if reg, ok := registry[code]; ok {
		return reg.status
	}
	return 500
}

// Fail writes the coded error response for a literal call site: the one-line
// replacement of direct c.Status(...).JSON(fiber.Map{"error": ...}) writes
// (spec DR4). It fully handles the response and returns nil on success.
func Fail(c *fiber.Ctx, code Code, args ...any) error {
	return Respond(c, New(code, args...))
}

// FailWrap is Fail with a preserved cause (errors.Is passthrough) for
// passthrough call sites.
func FailWrap(c *fiber.Ctx, err error, code Code, args ...any) error {
	return Respond(c, Wrap(err, code, args...))
}

// Respond is the single error exit (Fiber ErrorHandler terminus, spec 4.2).
// Decode order:
//  1. typed *Error: use its code/status/message;
//  2. registered sentinel (errors.Is): promote to the bound code, keep the
//     cause's own text as the message;
//  3. *fiber.Error: keep the status, map it to a generic code
//     (401/403/404/405/413 mapped, rest INTERNAL_ERROR);
//  4. INTERNAL_ERROR fallback with the cause rendered into the template.
//
// It always writes the uniform envelope (user ruling 2026-11-17) —
// {"code": <CODE>, "message": <text>, "data": null, "request_id": <id>} —
// with the code's registered HTTP status, the request_id field present when
// the request-id middleware stashed an id (ADR 0006), plus a structured logx
// line, and returns nil on success. The former "error" field name is dropped:
// the English text lives in "message" (the i18n keys err.<CODE> are
// unchanged).
func Respond(c *fiber.Ctx, err error) error {
	code, status, message := decode(err)
	body := &Envelope{Code: string(code), Message: message, Data: nil}
	attrs := []any{"method", c.Method(), "path", c.Path(), "code", string(code)}
	if rid := RequestIDOf(c); rid != "" {
		body.RequestID = rid
		attrs = append(attrs, "request_id", rid)
	}
	// The err attr renders the wrapped error itself (%v of err): for coded
	// errors that is "CODE: message", not the bare cause text.
	attrs = append(attrs, "err", err)
	// Log level by code: an expired session hitting protected endpoints is routine
	// client turnover (a stale localStorage token after a reseed/restart fires three
	// 401s per reload until re-login) — Warn keeps the error stream for real faults.
	if code == AUTH_UNAUTHENTICATED {
		logx.Component(logx.ComponentErrcode).Warn("request error", attrs...)
	} else {
		logx.Component(logx.ComponentErrcode).Error("request error", attrs...)
	}
	if jerr := c.Status(status).JSON(body); jerr != nil {
		return jerr
	}
	return nil
}

// Known reports whether code is present in the registry. The server's
// envelope middleware uses it as the double-wrap guard: a response body whose
// top-level "code" is "OK" or a registered code is already an envelope and
// must pass through unwrapped.
func Known(code Code) bool {
	if code == "" {
		return false
	}
	mu.RLock()
	defer mu.RUnlock()
	_, ok := registry[code]
	return ok
}

// decode resolves (code, status, message) for an error per the four-level
// order of spec 4.2.
func decode(err error) (code Code, status int, message string) {
	// Level 1: typed *Error carries code/status/message directly.
	var typed *Error
	if errors.As(err, &typed) {
		return typed.Code, typed.Status, typed.Message
	}
	// Level 2: registered sentinel matched via errors.Is is promoted to its
	// bound code; the message stays the cause's own (English) text.
	if c := sentinelCode(err); c != "" {
		reg := lookup(c)
		return c, reg.status, err.Error()
	}
	// Level 3: *fiber.Error keeps its status; the code maps by status. This
	// covers the require/bodyErr/panic channels.
	var fe *fiber.Error
	if errors.As(err, &fe) {
		c := fiberErrorCode(fe.Code)
		msg := fe.Message
		if msg == "" {
			// Empty-message fiber.Error (e.g. fiber.NewError(500) from a
			// panic path): never fall back to the raw registered template —
			// it may contain {placeholder} markers that would leak to
			// clients. Use a placeholder-free status text instead.
			msg = http.StatusText(fe.Code)
			if msg == "" {
				msg = "request failed"
			}
		}
		return c, fe.Code, msg
	}
	// Level 4: INTERNAL_ERROR fallback with the cause in the message.
	reg := lookup(INTERNAL_ERROR)
	if err == nil {
		return INTERNAL_ERROR, reg.status, "internal error"
	}
	return INTERNAL_ERROR, reg.status, formatTemplate(INTERNAL_ERROR, reg.template, err)
}

// sentinelCode returns the code bound to err via the sentinel table, or "".
func sentinelCode(err error) Code {
	if err == nil {
		return ""
	}
	mu.RLock()
	defer mu.RUnlock()
	for _, b := range sentinels {
		if errors.Is(err, b.sentinel) {
			return b.code
		}
	}
	return ""
}

// fiberErrorCode maps a Fiber error status to a generic code (spec 4.2
// level 3). 405 is the router's ErrMethodNotAllowed (methodExist scan) and
// 413 the BodyLimit rejection — both must name themselves, not collapse into
// INTERNAL_ERROR behind a non-500 status (ADR 0006).
func fiberErrorCode(status int) Code {
	switch status {
	case fiber.StatusUnauthorized:
		return AUTH_UNAUTHENTICATED
	case fiber.StatusForbidden:
		return PERM_DENIED
	case fiber.StatusNotFound:
		return NOT_FOUND
	case fiber.StatusMethodNotAllowed:
		return METHOD_NOT_ALLOWED
	case fiber.StatusRequestEntityTooLarge:
		return PAYLOAD_TOO_LARGE
	default:
		return INTERNAL_ERROR
	}
}

// lookup returns the registry entry for code, panicking when unregistered.
func lookup(code Code) registration {
	mu.RLock()
	defer mu.RUnlock()
	reg, ok := registry[code]
	if !ok {
		panic(fmt.Sprintf("errcode: code %s not registered", code))
	}
	return reg
}

// formatTemplate interpolates args into the {placeholder} template, replacing
// each placeholder with the next arg in order. An arg-count mismatch (call-site
// programmer error) degrades instead of panicking — this runs inside request
// handlers, and e2e caught a live 500-loop from one (POST /api/users/:id/password
// passing an arg to the argless NOT_FOUND template): extra args are appended as
// context, missing args render empty, and the mismatch is logged for the fix.
func formatTemplate(code Code, template string, args ...any) string {
	n := len(placeholderRe.FindAllString(template, -1))
	if n != len(args) {
		logx.Component(logx.ComponentErrcode).Warn("errcode: template arg mismatch",
			"code", string(code), "placeholders", n, "args", len(args))
		if n == 0 {
			return template + ": " + fmt.Sprint(args...)
		}
		for len(args) < n {
			args = append(args, "")
		}
	}
	if n == 0 {
		return template
	}
	escaped := strings.ReplaceAll(template, "%", "%%")
	return fmt.Sprintf(placeholderRe.ReplaceAllString(escaped, "%v"), args...)
}
