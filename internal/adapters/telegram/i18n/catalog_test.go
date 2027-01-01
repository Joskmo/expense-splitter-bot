package i18n_test

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/i18n"
)

func TestCatalogTranslations(t *testing.T) {
	for _, tc := range []struct {
		kind   reflect.Type
		en, ru any
	}{
		{reflect.TypeFor[i18n.Messages](), i18n.EN, i18n.RU},
		{reflect.TypeFor[i18n.AdminMessages](), i18n.AdminEN, i18n.AdminRU},
	} {
		t.Run(tc.kind.Name(), func(t *testing.T) {
			en, ru := catalogValue(tc.en), catalogValue(tc.ru)
			if !en.IsValid() || !ru.IsValid() || en.Type() != tc.kind || ru.Type() != tc.kind {
				t.Fatalf("expected both catalogs to contain %s", tc.kind)
			}
			for i := 0; i < tc.kind.NumField(); i++ {
				field := tc.kind.Field(i)
				if field.Type.Kind() != reflect.String {
					t.Errorf("%s is %s, want string", field.Name, field.Type)
					continue
				}
				enText, ruText := en.Field(i).String(), ru.Field(i).String()
				if strings.TrimSpace(enText) == "" {
					t.Errorf("EN.%s is blank", field.Name)
				}
				if strings.TrimSpace(ruText) == "" {
					t.Errorf("RU.%s is blank", field.Name)
				}
				enVerbs, ruVerbs := catalogFormatVerbs(enText), catalogFormatVerbs(ruText)
				if !slices.Equal(enVerbs, ruVerbs) {
					t.Errorf("%s: EN formatting verbs %q, RU formatting verbs %q", field.Name, enVerbs, ruVerbs)
				}
			}
		})
	}
}

func TestLocalizedLanguage(t *testing.T) {
	for _, tc := range []struct {
		name, override, telegramLanguage string
		want                             any
	}{
		{"Telegram Russian region", "", "ru-RU", i18n.RU},
		{"Telegram English region", "", "en-US", i18n.EN},
		{"English override", "en", "ru-RU", i18n.EN},
		{"Russian override", "ru", "en-US", i18n.RU},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := i18n.Localized(tc.override, tc.telegramLanguage)
			want := catalogValue(tc.want)
			if got == nil || !want.IsValid() || !reflect.DeepEqual(*got, want.Interface()) {
				t.Errorf("Localized(%q, %q) did not return the expected catalog", tc.override, tc.telegramLanguage)
			}
		})
	}
}

func catalogValue(catalog any) reflect.Value {
	return reflect.Indirect(reflect.ValueOf(catalog))
}

// Match a fmt directive, including optional argument indexes, width and precision.
var catalogDirective = regexp.MustCompile(`^%[+#0 -]*(?:\[[1-9][0-9]*\])?(?:[0-9]+|\*)?(?:\.(?:\[[1-9][0-9]*\])?(?:[0-9]+|\*)?)?(?:\[[1-9][0-9]*\])?([vTtbcdoOqxXUeEfFgGspw%])`)

func catalogFormatVerbs(text string) []string {
	var verbs []string
	for {
		i := strings.IndexByte(text, '%')
		if i < 0 {
			break
		}
		text = text[i:]
		match := catalogDirective.FindStringSubmatch(text)
		if match == nil {
			text = text[1:]
			continue
		}
		if match[1] != "%" {
			verbs = append(verbs, match[1])
		}
		text = text[len(match[0]):]
	}
	slices.Sort(verbs)
	return verbs
}

func TestCatalogFormatVerbsPreserveCountsAndIgnoreEscapedPercent(t *testing.T) {
	got := catalogFormatVerbs("%[2]s / %08.2f / %%s / %d / %s / %%%v")
	if want := []string{"d", "f", "s", "s", "v"}; !slices.Equal(got, want) {
		t.Errorf("formatting verbs = %q, want %q", got, want)
	}
}
