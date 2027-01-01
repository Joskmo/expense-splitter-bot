package bootstrap

import (
	"os"
	"testing"
)

func TestConfiguredModel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		unset bool
		want  string
	}{
		{name: "unset", unset: true, want: "gpt-6.2-sol"},
		{name: "empty", want: "gpt-6.2-sol"},
		{name: "whitespace", value: " \t\n", want: "gpt-6.2-sol"},
		{name: "override", value: " \tgpt-4.1-mini\n", want: "gpt-4.1-mini"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OPENAI_MODEL", tc.value)
			if tc.unset {
				if err := os.Unsetenv("OPENAI_MODEL"); err != nil {
					t.Fatal(err)
				}
			}
			if got := configuredModel(); got != tc.want {
				t.Errorf("configuredModel() = %q, want %q", got, tc.want)
			}
		})
	}
}
