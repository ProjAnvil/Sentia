// execgov.go: CLI seam for governed external tools (Python, Node, shell entry
// points). The command runs under the same policy, run records, and event sink
// as internal tool executions.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"encoding/json/v2"

	"sentia/internal/execgov"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
)

func execGovRunCmd(dataDir string, argv []string) error {
	if len(argv) > 0 && argv[0] == "--" {
		argv = argv[1:]
	}
	if len(argv) == 0 {
		return fmt.Errorf("execgov run requires a command")
	}
	logx.Setup(dataDir)
	st, err := openStoreWithEmbedder(dataDir, func(st *store.Store) error { return st.Seed() })
	if err != nil {
		return err
	}
	defer st.Close()

	policy := execgov.NewSettingsProvider(st).Policy(execgov.KindCommand)
	sink := &store.ExecGovEventSink{St: st}
	handle, err := execgov.NewSupervisor().Begin(execgov.BeginInput{
		Ctx:    context.Background(),
		Kind:   execgov.KindCommand,
		RefID:  argv[0],
		Policy: policy,
		Sink:   sink,
	})
	if err != nil {
		return err
	}
	policyJSON, _ := json.Marshal(map[string]any{
		"wall_clock_seconds":   int(policy.WallClock.Seconds()),
		"idle_timeout_seconds": int(policy.IdleTimeout.Seconds()),
		"grace_period_seconds": int(policy.GracePeriod.Seconds()),
	})
	now := time.Now().UTC()
	_ = st.CreateExecGovRun(&model.ExecGovRun{
		ID:             handle.ID(),
		Kind:           string(execgov.KindCommand),
		RefID:          argv[0],
		Status:         "running",
		StartedAt:      now,
		LastProgressAt: now,
		Deadline:       now.Add(policy.WallClock),
		PolicyJSON:     string(policyJSON),
	})
	result, runErr := execgov.NewSupervisor().RunCommand(execgov.CommandInput{
		Ctx:     handle.Context(),
		Handle:  handle,
		Kind:    execgov.KindCommand,
		RefID:   argv[0],
		Policy:  policy,
		Sink:    sink,
		Command: argv[0],
		Args:    argv[1:],
		Env:     os.Environ(),
		OnLine: func(_, line string) {
			handle.Progress(line)
			fmt.Println(line)
			_ = st.TouchExecGovRunProgress(handle.ID())
		},
	})
	reason := result.Reason
	if reason == "" {
		if runErr != nil {
			reason = execgov.ReasonFailed
		} else {
			reason = execgov.ReasonCompleted
		}
	}
	if current := handle.Reason(); current != "" {
		reason = current
	}
	errMsg := ""
	if runErr != nil {
		errMsg = runErr.Error()
	}
	_ = handle.Finish(reason, map[string]any{"exit_code": result.ExitCode, "error": errMsg})
	status := "success"
	if reason != execgov.ReasonCompleted {
		status = "failed"
	}
	_ = st.FinishExecGovRun(handle.ID(), status, string(reason), errMsg, map[string]any{"exit_code": result.ExitCode}, &result.ExitCode)
	fmt.Fprintf(os.Stderr, "execgov run %s: reason=%s exit=%d\n", handle.ID(), reason, result.ExitCode)
	return runErr
}
