package store

import "testing"

func TestLegacyLLMSettingsRemoved(t *testing.T) {
	removed := []string{
		"llm.base", "llm.key", "llm.model",
		"llm.task.requirement.base", "llm.task.requirement.key", "llm.task.requirement.model",
		"llm.task.spec.base", "llm.task.spec.key", "llm.task.spec.model",
		"llm.task.plan.base", "llm.task.plan.key", "llm.task.plan.model",
		"llm.task.testcase.base", "llm.task.testcase.key", "llm.task.testcase.model",
		"llm.task.release.base", "llm.task.release.key", "llm.task.release.model",
	}
	for _, key := range removed {
		if _, ok := KnownSettings[key]; ok {
			t.Fatalf("legacy setting %q must be removed", key)
		}
	}
	for _, key := range []string{"llm.mask", "llm.embed_provider", "llm.embed_model", "parser.config"} {
		if _, ok := KnownSettings[key]; !ok {
			t.Fatalf("setting %q must be retained", key)
		}
	}
}
