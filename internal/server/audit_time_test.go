// audit_time_test.go: GET /audit time-window filter (platform hardening spec §4 /
// Task 5). since/until are RFC3339 bounds applied as WHERE clauses before the
// existing before_id keyset/Limit flow; both are optional and compose with the
// keyset. A malformed timestamp is a coded 400 (VALIDATION_INVALID_PARAM),
// never a silently ignored parameter.
package server

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// auditTimeSeed inserts audit rows at fixed UTC offsets around a base instant so
// the window cases have deterministic boundaries; ids ascend with time.
func auditTimeSeed(t *testing.T, st *store.Store, base time.Time) {
	t.Helper()
	for _, off := range []time.Duration{-4 * time.Hour, -2 * time.Hour, 0, 2 * time.Hour, 4 * time.Hour} {
		if err := st.DB().Create(&model.AuditLog{
			Ts: base.Add(off), UserID: 1, UserName: "seeder",
			Action: "repo.create", EntityType: "repo", EntityID: 1, Detail: "seed",
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// TestAuditTimeFilter is the since/until table test: window bounds (inclusive on
// both edges), the since+until window, composition with the before_id keyset,
// and the coded 400 for malformed timestamps.
func TestAuditTimeFilter(t *testing.T) {
	_, st, app, token := designTestApp(t)
	base := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	auditTimeSeed(t, st, base) // ids 1..5 over ts = base-4h .. base+4h

	rfc := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339) }
	cases := []struct {
		name    string
		query   string
		wantIDs []int64
	}{
		{"no filter returns all", "", []int64{5, 4, 3, 2, 1}},
		{"since keeps the boundary row", "?since=" + rfc(0), []int64{5, 4, 3}},
		{"until keeps the boundary row", "?until=" + rfc(0), []int64{3, 2, 1}},
		{"since+until window", "?since=" + rfc(-2*time.Hour) + "&until=" + rfc(2*time.Hour), []int64{4, 3, 2}},
		{"since composes with before_id keyset", "?since=" + rfc(-4*time.Hour) + "&before_id=4", []int64{3, 2, 1}},
		{"until composes with before_id keyset", "?until=" + rfc(2*time.Hour) + "&before_id=4", []int64{3, 2, 1}},
		{"window matching nothing", "?since=" + rfc(24*time.Hour), []int64{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, body := designReq(t, app, token, fiber.MethodGet, "/api/audit"+tc.query, nil)
			if code != fiber.StatusOK {
				t.Fatalf("status = %d, want 200 (body=%s)", code, body)
			}
			var rows []model.AuditLog
			if err := json.Unmarshal([]byte(body), &rows); err != nil {
				t.Fatalf("decode rows: %v; body=%s", err, body)
			}
			if len(rows) != len(tc.wantIDs) {
				t.Fatalf("ids = %v, want %v", auditIDs(rows), tc.wantIDs)
			}
			for i := range rows {
				if rows[i].ID != tc.wantIDs[i] {
					t.Fatalf("ids = %v, want %v", auditIDs(rows), tc.wantIDs)
				}
			}
		})
	}

	// Malformed timestamps are coded 400s, not silent ignores ("2026-11-16T12:00:00"
	// lacks the RFC3339 timezone offset).
	for _, tc := range []struct{ name, query string }{
		{"invalid since", "?since=not-a-timestamp"},
		{"invalid until", "?until=2026-11-16T12:00:00"},
	} {
		t.Run(tc.name+" is a coded 400", func(t *testing.T) {
			code, body := designReq(t, app, token, fiber.MethodGet, "/api/audit"+tc.query, nil)
			if code != fiber.StatusBadRequest || !jsonCodeEquals(body, "VALIDATION_INVALID_PARAM") {
				t.Fatalf("%s: status=%d body=%s, want 400 VALIDATION_INVALID_PARAM", tc.query, code, body)
			}
		})
	}
}

// TestAuditTimeFilterOffsetBoundary pins the UTC normalization (PH-T5 review
// round 1): audit rows persist ts as UTC RFC3339 text ("...Z" via the driver's
// binding); an offset-form bound like 2026-11-17T02:00:00+08:00 must be
// normalized to its UTC instant (2026-11-16T18:00:00Z) before the WHERE
// comparison — otherwise the stored bound text compares lexically against the
// Z-suffixed rows and the window is wrong in both directions.
func TestAuditTimeFilterOffsetBoundary(t *testing.T) {
	_, st, app, token := designTestApp(t)
	// Reviewer's fixture: one row at 20:00Z; the +08:00 boundary is 18:00Z the
	// same day, so the row is INSIDE [boundary, ∞) and OUTSIDE (-∞, boundary].
	if err := st.DB().Create(&model.AuditLog{
		Ts: time.Date(2026, 11, 16, 20, 0, 0, 0, time.UTC), UserID: 1, UserName: "seeder",
		Action: "repo.create", EntityType: "repo", EntityID: 1, Detail: "seed",
	}).Error; err != nil {
		t.Fatal(err)
	}

	idsFor := func(query string) []int64 {
		t.Helper()
		code, body := designReq(t, app, token, fiber.MethodGet, "/api/audit"+query, nil)
		if code != fiber.StatusOK {
			t.Fatalf("%s: status=%d body=%s, want 200", query, code, body)
		}
		var rows []model.AuditLog
		if err := json.Unmarshal([]byte(body), &rows); err != nil {
			t.Fatalf("%s: decode rows: %v; body=%s", query, err, body)
		}
		return auditIDs(rows)
	}

	// "%2B" is the wire form of "+" in a query string (a raw "+" decodes as a
	// space); axios encodes offset timestamps exactly this way.
	if got := idsFor("?since=2026-11-17T02:00:00%2B08:00"); len(got) != 1 || got[0] != 1 {
		t.Fatalf("since=+08:00 (=18:00Z): ids=%v, want [1] (row 20:00Z is inside the window)", got)
	}
	if got := idsFor("?until=2026-11-17T02:00:00%2B08:00"); len(got) != 0 {
		t.Fatalf("until=+08:00 (=18:00Z): ids=%v, want [] (row 20:00Z is after the bound)", got)
	}
}

func auditIDs(rows []model.AuditLog) []int64 {
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	return ids
}
