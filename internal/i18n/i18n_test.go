package i18n

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

var (
	winEnvVarRe = regexp.MustCompile(`%[A-Z][A-Z0-9_]*%`)
	fmtVerbRe   = regexp.MustCompile(`%(?:\[\d+\])?[-+# 0]*(?:\*|\d+)?(?:\.(?:\*|\d+))?[vTtbcdoOqxXUeEfFgGsp%]`)
)

func extractFmtVerbs(s string) []string {
	cleaned := winEnvVarRe.ReplaceAllString(s, "")
	matches := fmtVerbRe.FindAllString(cleaned, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if m == "%%" {
			continue
		}
		out = append(out, m)
	}
	return out
}

func TestNormalizeAndForAndFmt(t *testing.T) {
	if got := Normalize("en_US"); got != LangEnUS {
		t.Fatalf("Normalize(en_US) = %q, want %q", got, LangEnUS)
	}
	if got := Normalize("EN"); got != LangEnUS {
		t.Fatalf("Normalize(EN) = %q, want %q", got, LangEnUS)
	}
	if got := Normalize("zh_CN"); got != LangZhCN {
		t.Fatalf("Normalize(zh_CN) = %q, want %q", got, LangZhCN)
	}
	if got := Normalize(""); got != LangZhCN {
		t.Fatalf("Normalize('') = %q, want %q", got, LangZhCN)
	}

	if For(LangEnUS).AppName != enStrings.AppName {
		t.Fatalf("For(LangEnUS) mismatch")
	}
	if For(LangZhCN).AppName != zhStrings.AppName {
		t.Fatalf("For(LangZhCN) mismatch")
	}
	if got := Fmt("Hello %s (%d)", "CarryDock", 42); got != "Hello CarryDock (42)" {
		t.Fatalf("Fmt got %q", got)
	}
}

func TestAllStringsNonEmptyAndFormatVerbsConsistent(t *testing.T) {
	zhVal := reflect.ValueOf(zhStrings)
	enVal := reflect.ValueOf(enStrings)
	typ := zhVal.Type()

	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if field.Type.Kind() != reflect.String {
			continue
		}
		zhStr := zhVal.Field(i).String()
		enStr := enVal.Field(i).String()
		if strings.TrimSpace(zhStr) == "" {
			t.Errorf("zhStrings.%s is empty", field.Name)
		}
		if strings.TrimSpace(enStr) == "" {
			t.Errorf("enStrings.%s is empty", field.Name)
		}

		zhVerbs := extractFmtVerbs(zhStr)
		enVerbs := extractFmtVerbs(enStr)
		if len(zhVerbs) != len(enVerbs) {
			t.Errorf("field %s format verb count mismatch: zh=%v (%q) vs en=%v (%q)", field.Name, zhVerbs, zhStr, enVerbs, enStr)
			continue
		}
		for idx := range zhVerbs {
			if zhVerbs[idx] != enVerbs[idx] {
				t.Errorf("field %s format verb #%d mismatch: zh=%q vs en=%q (zh=%q, en=%q)", field.Name, idx, zhVerbs[idx], enVerbs[idx], zhStr, enStr)
			}
		}
	}
}
