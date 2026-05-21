package antigravity

import "testing"

func TestDefaultModels_ContainsNewAndLegacyImageModels(t *testing.T) {
	t.Parallel()

	models := DefaultModels()
	byID := make(map[string]ClaudeModel, len(models))
	for _, m := range models {
		byID[m.ID] = m
	}

	requiredIDs := []string{
		"claude-opus-4-8",
		"claude-opus-4-6-thinking",
		"gemini-3.5-flash",
		"gemini-2.5-flash-image",
		"gemini-2.5-flash-image-preview",
		"gemini-3.1-flash-image",
		"gemini-3.1-flash-image-preview",
		"gemini-3-pro-image", // legacy compatibility
	}

	for _, id := range requiredIDs {
		if _, ok := byID[id]; !ok {
			t.Fatalf("expected model %q to be exposed in DefaultModels", id)
		}
	}
}

func TestDefaultGeminiModels_ContainsGemini35Flash(t *testing.T) {
	t.Parallel()

	models := DefaultGeminiModels()
	byName := make(map[string]GeminiModel, len(models))
	for _, m := range models {
		byName[m.Name] = m
	}

	model, ok := byName["models/gemini-3.5-flash"]
	if !ok {
		t.Fatalf("expected gemini-3.5-flash to be exposed in DefaultGeminiModels")
	}
	if model.DisplayName != "Gemini 3.5 Flash" {
		t.Fatalf("expected display name Gemini 3.5 Flash, got %q", model.DisplayName)
	}
	if len(model.SupportedGenerationMethods) == 0 {
		t.Fatalf("expected gemini-3.5-flash to advertise generation methods")
	}
}
