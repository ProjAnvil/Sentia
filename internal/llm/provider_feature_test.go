package llm

import (
	"reflect"
	"testing"
)

func TestProviderFeatures(t *testing.T) {
	want := []string{
		"requirement", "spec", "plan", "testcase", "release",
		"chat", "perception", "kb", "document_vision",
	}
	if !reflect.DeepEqual(ProviderFeatures, want) {
		t.Fatalf("ProviderFeatures = %v, want %v", ProviderFeatures, want)
	}
	for _, id := range want {
		if !ValidProviderFeature(id) {
			t.Fatalf("ValidProviderFeature(%q) = false, want true", id)
		}
	}
	for _, id := range []string{"", "unknown", "SPEC", "test-case"} {
		if ValidProviderFeature(id) {
			t.Fatalf("ValidProviderFeature(%q) = true, want false", id)
		}
	}
}
