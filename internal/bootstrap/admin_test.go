package bootstrap

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestConfiguredAdminIDAcceptsCanonicalDecimal(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		want  int64
	}{
		{"minimum", "1", 1},
		{"outer whitespace", " \t731406\r\n", 731406},
		{"maximum", "4503599627370495", 4503599627370495},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TG_ADMIN_ID", tc.value)
			got, err := configuredAdminID()
			if err != nil || got != tc.want {
				t.Fatalf("configuredAdminID() = (%d, %v), want (%d, nil)", got, err, tc.want)
			}
		})
	}
}

func TestConfiguredAdminIDRejectsInvalidValues(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
	}{
		{"unset", ""},
		{"empty", ""},
		{"whitespace only", " \t\r\n"},
		{"zero", "0"},
		{"leading zero", "0731406"},
		{"positive sign", "+731406"},
		{"negative sign", "-731406"},
		{"internal whitespace", "731 406"},
		{"non-ASCII digits", "７３１４０６"},
		{"nondecimal", "0xb2906"},
		{"above maximum", "4503599627370496"},
		{"beyond int64", "92233720368547758081234"},
		{"malformed with outer whitespace", " \tadmin-id-redaction-canary\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TG_ADMIN_ID", tc.value)
			if tc.name == "unset" {
				if err := os.Unsetenv("TG_ADMIN_ID"); err != nil {
					t.Fatal(err)
				}
			}
			_, err := configuredAdminID()
			assertAdminIDError(t, err)
			// Check the trimmed value too, since validation may trim before reporting an error.
			if value := strings.TrimSpace(tc.value); len(value) > 1 && strings.Contains(err.Error(), value) {
				t.Errorf("configuredAdminID() disclosed the invalid value: %v", err)
			}
		})
	}
}

func TestRunRejectsInvalidAdminIDBeforeStartup(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		unset bool
	}{
		{name: "unset", unset: true},
		{name: "malformed", value: "startup-admin-id-redaction-canary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TG_BOT_API_KEY", "123456789:abcdefghijklmnopqrstuvwxyzABCDEFGHI")
			t.Setenv("TG_ADMIN_ID", tc.value)
			if tc.unset {
				if err := os.Unsetenv("TG_ADMIN_ID"); err != nil {
					t.Fatal(err)
				}
			}
			dir := t.TempDir()
			t.Chdir(dir)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			err := Run(ctx)
			assertAdminIDError(t, err)
			if tc.value != "" && strings.Contains(err.Error(), tc.value) {
				t.Errorf("run() disclosed the invalid value: %v", err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("run() left files in the startup directory: %v", entries)
			}
		})
	}
}

func assertAdminIDError(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "TG_ADMIN_ID") {
		t.Fatalf("error = %v, want an error mentioning TG_ADMIN_ID", err)
	}
}
