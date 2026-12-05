package llm

// Provider feature IDs from the 2026-12-05 provider-registry spec (§3.2).
// Each ID names one product function that can bind its own LLM provider.
const (
	FeatureRequirement    = "requirement"
	FeatureSpec           = "spec"
	FeaturePlan           = "plan"
	FeatureTestcase       = "testcase"
	FeatureRelease        = "release"
	FeatureChat           = "chat"
	FeaturePerception     = "perception"
	FeatureKB             = "kb"
	FeatureDocumentVision = "document_vision"
)

// ProviderFeatures is the canonical feature catalog in API order.
var ProviderFeatures = []string{
	FeatureRequirement, FeatureSpec, FeaturePlan, FeatureTestcase, FeatureRelease,
	FeatureChat, FeaturePerception, FeatureKB, FeatureDocumentVision,
}

// ValidProviderFeature reports whether id is a product function with provider binding.
func ValidProviderFeature(id string) bool {
	for _, feature := range ProviderFeatures {
		if feature == id {
			return true
		}
	}
	return false
}
