//go:build darwin || windows

package main

import "testing"

// TestAdminPromptLanguage: the administrator prompt is in the language the app shows, and in English for one this build does not ship and before the app has said.
func TestAdminPromptLanguage(t *testing.T) {
	const en = "Spruce needs administrator rights to run the selected maintenance tasks."
	for language, want := range map[string]string{"zh-Hans": "Spruce 需要管理员权限来执行所选的维护任务。", "en": en, "fr": en, "": en} {
		if got := adminPrompt(language); got != want {
			t.Errorf("adminPrompt(%q) = %q, want %q", language, got, want)
		}
	}
}
