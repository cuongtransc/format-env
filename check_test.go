package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestTemplateProblemsFlagSecretLikeKeysWithValues(t *testing.T) {
	tmpl := strings.Join([]string{
		"DB_PASS={{ .DB_PASS }}", // bare: fine
		"API_KEY=",               // empty: fine
		"JWT_SECRET={{ df .JWT_SECRET \"dev\" }}", // a default: flagged
		"STRIPE_TOKEN=sk_live_x",                  // a literal: flagged
		"MONKEY=banana",                           // not secret-like (no _KEY suffix)
		"SSH_KEY=abc",                             // flagged
		"# PRIVATE_URL=ignored comment",           // a comment is not a key line
		"PORT={{ df .PORT \"8000\" }}",            // not secret-like
	}, "\n")
	got := templateProblems(tmpl, nil)
	want := []string{"JWT_SECRET", "STRIPE_TOKEN", "SSH_KEY"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("templateProblems() = %v, want %v", got, want)
	}
}

func TestMissingKeysCountsCommentedDeclarationsAndUsesByteOrder(t *testing.T) {
	tmpl := "DB_HOST={{ .DB_HOST }}\n# SENTRY_DSN=\nA_B=1\n"
	keys := []string{"DB_HOST", "SENTRY_DSN", "AB_C", "A_B", "Z", "AB_C", ""}
	got := missingKeys(tmpl, keys)
	want := []string{"AB_C", "Z"} // deduplicated, blank lines skipped, byte order
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("missingKeys() = %v, want %v", got, want)
	}
}

func TestUnusedKeysListsUncommentedTemplateKeysTheAppDoesNotRead(t *testing.T) {
	tmpl := "B=1\nA={{ .A }}\n# OPTIONAL=x\nSTALE=1\n  OLD=2\n"
	got := unusedKeys(tmpl, []string{"A", " B ", ""})
	want := []string{"OLD", "STALE"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unusedKeys() = %v, want %v", got, want)
	}
}
