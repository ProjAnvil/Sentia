// envelope.go: the uniform response envelope for the /api surface (user
// ruling 2026-11-17, supersedes ADR 0006 §1's no-envelope verdict). Every
// /api JSON success body is re-wrapped AFTER the handler runs as
// {"code":"OK","message":"ok","data":<original body>,"request_id":<id>};
// error bodies already carry the envelope because errcode.Respond (the single
// error exit, including the Fiber ErrorHandler terminus) emits
// {"code","message","data":null,"request_id"} directly. HTTP status codes are
// preserved — the envelope adds uniformity, not flattening — and the five
// frozen success shapes of ADR 0006 §1 (bare resource, bare array, write
// confirmation, pagination envelope, 202 + poll handle) ride unchanged
// inside data. Implemented as post-Next middleware so no call site changes.
package server

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
)

// envelopeCodeOK is the success code of the uniform envelope. It is
// deliberately NOT an errcode registry entry: the registry counts only error
// codes (73, spec table), and "OK" never appears in err.<CODE> i18n keys.
const envelopeCodeOK = "OK"

// envelopeMessageOK is the fixed success message.
const envelopeMessageOK = "ok"

// apiEnvelopeMiddleware wraps every /api JSON success body in the uniform
// envelope. Scope (user ruling 2026-11-17): the Sentia /api group ONLY —
//   - /api/knot/* (the embedded Knot engine's own surface, ADR 0002) is carved
//     out by path: the Knot Mount registers /api/knot on the app AFTER this
//     Use, so the group's prefix coverage would otherwise swallow it (see the
//     Mount ordering comment in server.go Handler());
//   - /mcp (JSON-RPC), the SPA static dist and non-/api paths pass through;
//   - non-JSON and empty bodies pass through byte-identical.
//
// Error paths never touch the body here: a non-nil Next() error is returned
// for the Fiber ErrorHandler to write via errcode.Respond (already the
// envelope), and non-2xx bodies that handlers wrote themselves (errcode.Fail
// returns nil after writing) are recognized by their registered top-level
// "code" and passed through unchanged — the double-wrap guard. A 2xx body
// whose top-level "code" is "OK" or a registered code is likewise already an
// envelope and passes through.
func apiEnvelopeMiddleware(c *fiber.Ctx) error {
	p := c.Path()
	if p != "/api" && !strings.HasPrefix(p, "/api/") {
		return c.Next()
	}
	if p == "/api/knot" || strings.HasPrefix(p, "/api/knot/") {
		return c.Next()
	}
	err := c.Next()
	if err != nil {
		// The ErrorHandler (errcode.Respond) writes the error envelope.
		return err
	}
	resp := c.Response()
	if resp.StatusCode() < 200 || resp.StatusCode() > 299 {
		// Error bodies were written by errcode.Respond/errcode.Fail — they
		// already are the envelope.
		return nil
	}
	body := resp.Body()
	if len(body) == 0 || !bytes.HasPrefix(resp.Header.ContentType(), []byte("application/json")) {
		return nil
	}
	if !json.Valid(body) {
		// A non-JSON body mislabeled application/json: never guess, pass
		// through byte-identical.
		return nil
	}
	// Double-wrap guard: a top-level "code" that is "OK" or a registered
	// registry code marks an already-enveloped body (Respond/Fail outputs).
	var probe struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &probe) == nil && isEnvelopeCode(probe.Code) {
		return nil
	}
	wrapped, merr := json.Marshal(&errcode.Envelope{
		Code:      envelopeCodeOK,
		Message:   envelopeMessageOK,
		Data:      json.RawMessage(body),
		RequestID: errcode.RequestIDOf(c),
	})
	if merr != nil {
		return nil // unreachable for validated bodies; pass through untouched
	}
	resp.SetBody(wrapped)
	resp.Header.SetContentLength(len(wrapped))
	return nil
}

// isEnvelopeCode reports whether a top-level "code" value marks an
// already-enveloped body: the success code or any registered error code.
// Domain payloads whose own "code" field happens to collide with neither
// (e.g. enum designs with code "OrderStatus") still wrap normally.
func isEnvelopeCode(code string) bool {
	return code == envelopeCodeOK || errcode.Known(errcode.Code(code))
}
