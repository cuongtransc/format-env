package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunExitCodes(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "DB_HOST={{ .DB_HOST }}\nAPI_TOKEN=literal\n")
	keys := filepath.Join(t.TempDir(), "keys")
	writeTestFile(t, keys, "DB_HOST\nMISSING_ONE\n")

	tests := []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"no arguments prints usage and succeeds", []string{}, 0, ""},
		{"check-template finds a secret", []string{"--check-template", dir}, 1, "API_TOKEN: secret-like key must be bare (API_TOKEN={{ .API_TOKEN }}) in the template\n"},
		{"missing keys", []string{"--missing", keys, dir}, 1, "MISSING_ONE\n"},
		{"render needs stages", []string{dir}, 2, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tt.args, strings.NewReader(""), &out, &errOut)
			if code != tt.code || (tt.out != "" && out.String() != tt.out) {
				t.Fatalf("run(%v) = %d, out %q, err %q; want %d, %q", tt.args, code, out.String(), errOut.String(), tt.code, tt.out)
			}
		})
	}
}

func TestMissingKeysReadFromStdin(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "A=\n")
	var out bytes.Buffer
	code := run([]string{"--missing", "-", dir}, strings.NewReader("A\nB\n"), &out, &bytes.Buffer{})
	if code != 1 || out.String() != "B\n" {
		t.Fatalf("run(--missing -) = %d, %q", code, out.String())
	}
}

func TestVersionFlagPrintsTheBuildVersion(t *testing.T) {
	old := version
	version = "v9.9.9"
	defer func() { version = old }()

	var out bytes.Buffer
	if code := run([]string{"--version"}, strings.NewReader(""), &out, &bytes.Buffer{}); code != 0 {
		t.Fatalf("run(--version) = %d, want 0", code)
	}
	if out.String() != "fenv v9.9.9\n" {
		t.Fatalf("--version printed %q", out.String())
	}
}

func TestAnUnstampedBuildSaysDev(t *testing.T) {
	if version != "dev" {
		t.Fatalf("default version = %q, want dev (release builds stamp it with -ldflags)", version)
	}
}

func TestSecretPatternAddsKeyNamesToTheCheck(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"),
		"DATABASE_URL={{ df .DATABASE_URL \"postgres://u:p@db/app\" }}\nSENTRY_DSN=https://k@sentry/1\nREDIS_URL={{ .REDIS_URL }}\nPORT=8000\n")

	tests := []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"without the flag a connection URL passes", []string{"--check-template", dir}, 0, ""},
		{"the pattern adds names, bare stays fine", []string{"--check-template", "--secret-pattern", "DATABASE_URL|REDIS_URL|DSN", dir}, 1,
			"DATABASE_URL: secret-like key must be bare (DATABASE_URL={{ .DATABASE_URL }}) in the template\n" +
				"SENTRY_DSN: secret-like key must be bare (SENTRY_DSN={{ .SENTRY_DSN }}) in the template\n"},
		{"a bad pattern is a usage error", []string{"--check-template", "--secret-pattern", "(", dir}, 2, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tt.args, strings.NewReader(""), &out, &errOut)
			if code != tt.code || out.String() != tt.out {
				t.Fatalf("run(%v) = %d, out %q, err %q; want %d, %q", tt.args, code, out.String(), errOut.String(), tt.code, tt.out)
			}
		})
	}
}

func TestKeysReportsBothDirections(t *testing.T) {
	dir := t.TempDir()
	tmpl := filepath.Join(dir, "_template.env")
	writeTestFile(t, tmpl, "A=1\n# OPTIONAL=\nSTALE=1\n")
	cases := []struct {
		name, keys string
		code       int
		want       string
	}{
		{"same set", "A\nSTALE\nOPTIONAL\n", 0, ""},
		{"both", "A\nNEW\n", 1, "NEW: in the key list, not declared in " + tmpl + "\nSTALE: set in " + tmpl + ", not in the key list\n"},
		{"comments and blanks in the list", "# from config.go\nA\n\nSTALE\n", 0, ""},
	}
	for _, c := range cases {
		var out bytes.Buffer
		code := run([]string{"--keys", "-", dir}, strings.NewReader(c.keys), &out, &bytes.Buffer{})
		if code != c.code || out.String() != c.want {
			t.Errorf("%s: run(--keys -) = %d, %q; want %d, %q", c.name, code, out.String(), c.code, c.want)
		}
	}
}

func TestKeysWithAnEmptyListIsAnError(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "A=1\n")
	var errOut bytes.Buffer
	code := run([]string{"--keys", "-", dir}, strings.NewReader("\n"), &bytes.Buffer{}, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "no keys") {
		t.Fatalf("run(--keys -) with no keys = %d, %q; want 2 and a message", code, errOut.String())
	}
}

func TestKeysReadsExportAndSpacedLinesLikeTheRenderer(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "export A=1\nB = 2\n# export C=\n")
	var out bytes.Buffer
	code := run([]string{"--keys", "-", dir}, strings.NewReader("A\nB\nC\n"), &out, &bytes.Buffer{})
	if code != 0 || out.String() != "" {
		t.Fatalf("run(--keys -) = %d, %q; want 0 and no output", code, out.String())
	}
}

func TestKeysAndCheckTemplateTogetherReportEverything(t *testing.T) {
	dir := t.TempDir()
	tmpl := filepath.Join(dir, "_template.env")
	writeTestFile(t, tmpl, "A=1\nAPI_TOKEN=literal\nSTALE=1\n")
	want := "NEW: in the key list, not declared in " + tmpl + "\n" +
		"STALE: set in " + tmpl + ", not in the key list\n" +
		"API_TOKEN: secret-like key must be bare (API_TOKEN={{ .API_TOKEN }}) in the template\n"
	for _, args := range [][]string{
		{"--keys", "-", "--check-template", dir},
		{"--check-template", "--keys", "-", dir},
	} {
		var out bytes.Buffer
		code := run(args, strings.NewReader("A\nAPI_TOKEN\nNEW\n"), &out, &bytes.Buffer{})
		if code != 1 || out.String() != want {
			t.Errorf("run(%v) = %d, %q; want 1, %q", args, code, out.String(), want)
		}
	}
}

func TestFlagCombinationsThatWouldSkipACheckAreRefused(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "A=1\n")
	keys := filepath.Join(t.TempDir(), "keys")
	writeTestFile(t, keys, "A\n")
	for _, args := range [][]string{
		{"--keys", keys, "--secret-pattern", "URL", dir},
		{"--keys", keys, "--missing", keys, dir},
		{"--missing", keys, "--check-template", dir},
		{"--keys", "", dir},
		{"--keys", filepath.Join(dir, "absent"), dir},
	} {
		var out, errOut bytes.Buffer
		code := run(args, strings.NewReader(""), &out, &errOut)
		if code != 2 || errOut.Len() == 0 {
			t.Errorf("run(%v) = %d, out %q, err %q; want 2 and a message", args, code, out.String(), errOut.String())
		}
	}
}
