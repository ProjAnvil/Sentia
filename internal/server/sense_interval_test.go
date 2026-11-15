// sense_interval_test.go: periodic repo sense loop + its hot settings key (Task 7,
// design-auto-perception D9) — the repo.senseIntervalMinutes resolver treats "0" /
// unset / invalid as disabled (0) and a positive integer as minutes, reading through
// the store on every call (a settings change is visible on the next call); the loop
// body is exercised through its seams (interval / repos / sense / sleep) so no real
// timer is ever started — a disabled round must not even list repos (it only parks at
// the fixed check cadence), an enabled round scans every repo sequentially with
// SenseRepo(id, false, "") semantics (the HEAD-unchanged skip is SenseRepo's own
// concern, not the loop's), a failing repo is logged and the round continues, and a
// setting flipped on later is picked up after the disabled check cadence. Store uses
// OpenPlain (no vec0 in the test binary, see mcpserver_test.go).
package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"sentia/internal/model"
	"sentia/internal/store"
)

func senseIntervalStore(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/sense_interval.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// TestSenseIntervalResolver: unset (the shipped default "0") disables; "0"/garbage/
// negative/fractional values disable; a positive integer is minutes.
func TestSenseIntervalResolver(t *testing.T) {
	st := senseIntervalStore(t)
	if got := senseInterval(st); got != 0 {
		t.Fatalf("unset senseInterval = %v, want 0 (disabled default)", got)
	}
	tests := []struct {
		name string
		set  string
		want time.Duration
	}{
		{"explicit zero disables", "0", 0},
		{"positive minutes", "5", 5 * time.Minute},
		{"another positive value", "30", 30 * time.Minute},
		{"whitespace tolerated", " 7 ", 7 * time.Minute},
		{"garbage disables", "abc", 0},
		{"negative disables", "-5", 0},
		{"fractional disables (integer minutes only)", "2.5", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := st.SetSetting(settingRepoSenseInterval, tt.set); err != nil {
				t.Fatal(err)
			}
			if got := senseInterval(st); got != tt.want {
				t.Fatalf("senseInterval(setting %q) = %v, want %v", tt.set, got, tt.want)
			}
		})
	}
}

// TestSenseIntervalResolverHotRead: the resolver is a hot settings read — a changed
// value is visible on the very next call (no restart, no caching), including the
// clear-back-to-disabled direction (SetSetting "" deletes the row).
func TestSenseIntervalResolverHotRead(t *testing.T) {
	st := senseIntervalStore(t)
	if err := st.SetSetting(settingRepoSenseInterval, "5"); err != nil {
		t.Fatal(err)
	}
	if got := senseInterval(st); got != 5*time.Minute {
		t.Fatalf("senseInterval = %v, want 5m", got)
	}
	if err := st.SetSetting(settingRepoSenseInterval, "10"); err != nil {
		t.Fatal(err)
	}
	if got := senseInterval(st); got != 10*time.Minute {
		t.Fatalf("after change senseInterval = %v, want 10m (hot read)", got)
	}
	if err := st.SetSetting(settingRepoSenseInterval, ""); err != nil {
		t.Fatal(err)
	}
	if got := senseInterval(st); got != 0 {
		t.Fatalf("after clear senseInterval = %v, want 0", got)
	}
}

// senseCall records one loop-driven scan with the exact SenseRepo arguments.
type senseCall struct {
	id    int64
	force bool
	lang  string
}

// TestSenseLoopDisabledRoundDoesNothing: while the interval is disabled the loop must
// not list or scan anything — it parks at the fixed check cadence and re-reads the
// setting. sleep returning false stands in for ctx cancellation, so the call returns.
func TestSenseLoopDisabledRoundDoesNothing(t *testing.T) {
	listed, sensed := 0, 0
	var slept []time.Duration
	deps := senseLoopDeps{
		interval: func() time.Duration { return 0 },
		repos: func() ([]model.Repo, error) {
			listed++
			return nil, nil
		},
		sense: func(repoID int64, force bool, lang string) error {
			sensed++
			return nil
		},
		sleep: func(ctx context.Context, d time.Duration) bool {
			slept = append(slept, d)
			return false // ctx-done stand-in: stop the loop
		},
	}
	runSenseLoop(context.Background(), deps)
	if len(slept) != 1 || slept[0] != senseLoopDisabledPoll {
		t.Fatalf("disabled round sleeps = %v, want exactly one %v re-check", slept, senseLoopDisabledPoll)
	}
	if listed != 0 || sensed != 0 {
		t.Fatalf("disabled round listed repos %d times / sensed %d times, want 0/0", listed, sensed)
	}
}

// TestSenseLoopCancelledCtxIsNoop: a ctx already done at entry must return without
// reading the setting, listing repos or sleeping.
func TestSenseLoopCancelledCtxIsNoop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reads, listed, slept := 0, 0, 0
	deps := senseLoopDeps{
		interval: func() time.Duration { reads++; return time.Minute },
		repos: func() ([]model.Repo, error) {
			listed++
			return nil, nil
		},
		sense: func(repoID int64, force bool, lang string) error { return nil },
		sleep: func(ctx context.Context, d time.Duration) bool {
			slept++
			return false
		},
	}
	runSenseLoop(ctx, deps)
	if reads != 0 || listed != 0 || slept != 0 {
		t.Fatalf("cancelled ctx: interval reads=%d listings=%d sleeps=%d, want 0/0/0", reads, listed, slept)
	}
}

// TestSenseLoopEnabledRoundScansAllRepos (TestSenseLoopSkipsUnchanged in the brief):
// an enabled round scans every repo sequentially with the exact SenseRepo(id, false,
// "") call shape — the HEAD-unchanged skip lives inside SenseRepo, so the loop always
// calls through and lets it decide. A failing repo is logged and the round continues
// with the remaining repos; afterwards the loop parks for the configured interval.
func TestSenseLoopEnabledRoundScansAllRepos(t *testing.T) {
	var calls []senseCall
	var slept []time.Duration
	deps := senseLoopDeps{
		interval: func() time.Duration { return 5 * time.Minute },
		repos: func() ([]model.Repo, error) {
			return []model.Repo{{ID: 1}, {ID: 2}, {ID: 3}}, nil
		},
		sense: func(repoID int64, force bool, lang string) error {
			calls = append(calls, senseCall{repoID, force, lang})
			if repoID == 2 {
				return errors.New("boom") // one repo fails; the round must continue
			}
			return nil
		},
		sleep: func(ctx context.Context, d time.Duration) bool {
			slept = append(slept, d)
			return false
		},
	}
	runSenseLoop(context.Background(), deps)
	want := []senseCall{{1, false, ""}, {2, false, ""}, {3, false, ""}}
	if len(calls) != len(want) {
		t.Fatalf("sense calls = %v, want %v (failure must not stop the round)", calls, want)
	}
	for i, c := range calls {
		if c != want[i] {
			t.Fatalf("sense call %d = %+v, want %+v", i, c, want[i])
		}
	}
	if len(slept) != 1 || slept[0] != 5*time.Minute {
		t.Fatalf("post-round sleeps = %v, want exactly one 5m park", slept)
	}
}

// TestSenseLoopPicksUpEnablement: disabled rounds park at the check cadence without
// exiting; once the setting flips on, the very next round scans (interval changes
// apply next round — the resolver is re-read every round).
func TestSenseLoopPicksUpEnablement(t *testing.T) {
	rounds := 0
	scans := 0
	deps := senseLoopDeps{
		interval: func() time.Duration {
			rounds++
			if rounds <= 2 {
				return 0 // two disabled check rounds first
			}
			return 3 * time.Minute
		},
		repos: func() ([]model.Repo, error) {
			return []model.Repo{{ID: 7}}, nil
		},
		sense: func(repoID int64, force bool, lang string) error {
			scans++
			return nil
		},
		sleep: func(ctx context.Context, d time.Duration) bool {
			// Rounds 1-2 are disabled check parks; round 3's park ends the loop.
			return rounds <= 2
		},
	}
	runSenseLoop(context.Background(), deps)
	if rounds != 3 {
		t.Fatalf("interval reads = %d, want 3 (two disabled checks + one enabled round)", rounds)
	}
	if scans != 1 {
		t.Fatalf("scans = %d, want 1 (the first enabled round scans)", scans)
	}
}

// TestSenseLoopListFailureParks: a failed repo listing is logged and the round ends
// without any scan call; the loop parks for the full interval and retries next round.
func TestSenseLoopListFailureParks(t *testing.T) {
	sensed, slept := 0, 0
	deps := senseLoopDeps{
		interval: func() time.Duration { return 5 * time.Minute },
		repos: func() ([]model.Repo, error) {
			return nil, errors.New("db gone")
		},
		sense: func(repoID int64, force bool, lang string) error {
			sensed++
			return nil
		},
		sleep: func(ctx context.Context, d time.Duration) bool {
			slept++
			return false
		},
	}
	runSenseLoop(context.Background(), deps)
	if sensed != 0 {
		t.Fatalf("scans after list failure = %d, want 0", sensed)
	}
	if slept != 1 {
		t.Fatalf("parks after list failure = %d, want 1", slept)
	}
}

// TestSenseLoopStopsBetweenRepos: ctx cancellation mid-round stops the loop between
// two repos — the remaining repos of that round are not scanned.
func TestSenseLoopStopsBetweenRepos(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var calls []int64
	deps := senseLoopDeps{
		interval: func() time.Duration { return 5 * time.Minute },
		repos: func() ([]model.Repo, error) {
			return []model.Repo{{ID: 1}, {ID: 2}}, nil
		},
		sense: func(repoID int64, force bool, lang string) error {
			calls = append(calls, repoID)
			if repoID == 1 {
				cancel() // the loop must observe this before repo 2
			}
			return nil
		},
		sleep: func(ctx context.Context, d time.Duration) bool { return false },
	}
	runSenseLoop(ctx, deps)
	if len(calls) != 1 || calls[0] != 1 {
		t.Fatalf("scans after mid-round cancel = %v, want only [1]", calls)
	}
}

// TestSenseLoopProductionWiring: the Server-wired seams must read the real store
// (hot) and list real repos, and the production sleep must honor an already-done
// ctx immediately (no real waiting) — the glue the seam tests substitute away.
func TestSenseLoopProductionWiring(t *testing.T) {
	st := senseIntervalStore(t)
	s := &Server{St: st}
	deps := s.senseLoopDeps()
	if got := deps.interval(); got != 0 {
		t.Fatalf("wired interval on unset setting = %v, want 0", got)
	}
	if err := st.SetSetting(settingRepoSenseInterval, "5"); err != nil {
		t.Fatal(err)
	}
	if got := deps.interval(); got != 5*time.Minute {
		t.Fatalf("wired interval after setting 5 = %v, want 5m (hot read through the store)", got)
	}
	repos, err := deps.repos()
	if err != nil {
		t.Fatalf("wired repo list: %v", err)
	}
	if len(repos) != 0 {
		t.Fatalf("wired repo list on empty store = %d rows, want 0", len(repos))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if deps.sleep(ctx, time.Hour) {
		t.Fatal("production sleep on done ctx = true, want false (immediate stop, no waiting)")
	}
}
