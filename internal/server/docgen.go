// docgen.go: the superpowers document generator injected into the workflow engine
// (template-mgmt spec 2026-11-20 §D6). B4/B5 with a "superpowers" engine pin call
// GenerateDoc per shard: the seeded superpowers plugin is materialized and the claude
// executor runs once with an SDD doc-writing prompt in a scratch dir — no worktree,
// branch or pipeline semantics (those belong to the coding runner). Every failure
// surfaces as an error; the ENGINE degrades to template rendering, so this layer
// never needs its own fallback policy.
package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"sentia/internal/agent"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
	"sentia/internal/workflow"
)

const superpowersPluginName = "superpowers"

// superpowersDocGen implements workflow.DocGenerator over the plugin registry +
// executor registry. It is read-only against the store except for plugin lookups.
type superpowersDocGen struct {
	st      *store.Store
	dataDir string
}

// docGenTimeout reads gen.<kind>.timeout (seconds); 0/invalid falls back to 300s.
func (g *superpowersDocGen) docGenTimeout(kind string) time.Duration {
	if v, err := strconv.Atoi(strings.TrimSpace(g.st.GetSetting("gen." + kind + ".timeout"))); err == nil && v > 0 {
		return time.Duration(v) * time.Second
	}
	return 300 * time.Second
}

// GenerateDoc runs one executor turn and returns the final text as the document.
func (g *superpowersDocGen) GenerateDoc(ctx context.Context, in workflow.DocGenInput) (string, error) {
	ex, err := agent.FindExecutor("claude")
	if err != nil {
		return "", err
	}
	if ok, reason := ex.Available(); !ok {
		return "", fmt.Errorf("claude executor unavailable: %s", reason)
	}
	plugin, err := g.st.GetPluginByName(superpowersPluginName)
	if err != nil {
		return "", fmt.Errorf("superpowers plugin not installed (see the plugin settings page)")
	}
	if !plugin.Enabled {
		return "", fmt.Errorf("superpowers plugin is disabled")
	}
	// Resolve the materialization URL the same way buildPluginSnapshot does for dispatches:
	// PluginItem.GitURL is runtime-only — market/git items get it from the registry via
	// RegistryID, local items point at <dataDir>/agent/plugins/<name>.
	item := *plugin
	switch item.SourceType {
	case "market", "git":
		regs, rerr := g.st.ListRegistries()
		if rerr != nil {
			return "", fmt.Errorf("plugin registry read failed: %w", rerr)
		}
		for _, r := range regs {
			if r.ID == plugin.RegistryID {
				item.GitURL = r.GitURL
			}
		}
		if item.GitURL == "" {
			return "", fmt.Errorf("superpowers registry entry (id %d) not found", plugin.RegistryID)
		}
	case "local":
		item.GitURL = filepath.Join(g.dataDir, "agent", "plugins", item.Name)
	default:
		return "", fmt.Errorf("superpowers source type %q unsupported", item.SourceType)
	}
	mps, err := agent.MaterializePlugins(filepath.Join(g.dataDir, "agent", "plugins"), []model.PluginItem{item})
	if err != nil {
		return "", fmt.Errorf("superpowers materialization failed: %w", err)
	}
	dir := filepath.Join(g.dataDir, "agent", "docgen")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tctx, cancel := context.WithTimeout(ctx, g.docGenTimeout(in.Kind))
	defer cancel()
	res, err := ex.Run(agent.ExecInput{
		Ctx:          tctx,
		Worktree:     dir,
		SystemPrompt: docGenSystemPrompt(in.Kind),
		UserPrompt:   docGenUserPrompt(in),
		Plugins:      mps,
		MaxTurns:     40,
		OnEvent: func(channel, text string, _ map[string]any) {
			// Progress bridge: keep node-level visibility without a pipeline identity
			// (events land in the server log; the workflows drawer shows the doc result).
			if channel == "system" {
				logx.Component(logx.ComponentDocgen).Info(fmt.Sprintf("docgen[%s]: %s", in.Kind, text))
			}
		},
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.FinalText), nil
}

// docGenSystemPrompt: one SDD document per call. The final reply must be the document
// itself (the engine saves FinalText verbatim as the next spec/plan version).
func docGenSystemPrompt(kind string) string {
	if kind == "plan" {
		return "You are the Sentia plan writer running with the superpowers SDD workflow. " +
			"Use the superpowers planning skills (spec as the source of truth). Write ONE implementation " +
			"plan document in markdown for the shard described by the user. Organize it as phased tasks " +
			"with stable T-numbering, user-story traceability, and a verification section per task. " +
			"Your final reply must be the complete plan document and NOTHING else — no preamble, no code fences."
	}
	return "You are the Sentia spec writer running with the superpowers SDD workflow. " +
		"Use the superpowers spec-writing skills. Write ONE feature specification in markdown for the " +
		"shard described by the user: user stories, numbered functional requirements, edge cases, " +
		"success criteria, and explicit assumptions. Your final reply must be the complete spec document " +
		"and NOTHING else — no preamble, no code fences."
}

// docGenUserPrompt assembles the shard context (requirement digest + exploration
// report + spec on the plan path).
func docGenUserPrompt(in workflow.DocGenInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Feature: %s\n", in.FeatureTitle)
	fmt.Fprintf(&b, "Shard (system requirement): %s\n", in.ShardTitle)
	fmt.Fprintf(&b, "Target service/repo: %s\n\n", in.RepoName)
	b.WriteString("Requirement input:\n")
	b.WriteString(in.Requirements)
	b.WriteString("\n")
	if in.Exploration != "" {
		b.WriteString("\nExploration report (code survey):\n" + in.Exploration + "\n")
	}
	if in.Spec != "" {
		b.WriteString("\nApproved spec (the plan must trace to it):\n" + in.Spec + "\n")
	}
	return b.String()
}
