package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDefaultFunc(t *testing.T) {
	tests := []struct {
		name     string
		value    any
		fallback string
		want     string
	}{
		{name: "missing value", value: nil, fallback: "default", want: "default"},
		{name: "empty value", value: "", fallback: "default", want: "default"},
		{name: "configured value", value: "custom", fallback: "default", want: "custom"},
		{name: "non-string value", value: 123, fallback: "default", want: "default"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := defaultFunc(tt.value, tt.fallback); got != tt.want {
				t.Fatalf("defaultFunc(%v, %q) = %q, want %q", tt.value, tt.fallback, got, tt.want)
			}
		})
	}
}

func TestReadConfigFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.env")
	content := "\n# comment\n KEY = value \nTOKEN=abc=123\nINVALID\nEMPTY=\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := readConfigFile(path)
	if err != nil {
		t.Fatalf("readConfigFile() error = %v", err)
	}
	want := map[string]string{
		"KEY":   "value",
		"TOKEN": "abc=123",
		"EMPTY": "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readConfigFile() = %#v, want %#v", got, want)
	}
}

func TestFormatEnv(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "STAGE={{ .STAGE }}\nPORT={{ df .PORT \"8000\" }}\n")
	writeTestFile(t, filepath.Join(dir, "dev.env"), "STAGE=dev\n")

	if err := formatEnv(dir, "dev"); err != nil {
		t.Fatalf("formatEnv() error = %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "dev.env"))
	if err != nil {
		t.Fatal(err)
	}
	want := "STAGE=dev\nPORT=8000\n"
	if string(got) != want {
		t.Fatalf("formatted env = %q, want %q", got, want)
	}
}

func TestFormatEnvCreatesMissingStage(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "PORT={{ df .PORT \"8000\" }}\n")

	if err := formatEnv(dir, "dev"); err != nil {
		t.Fatalf("formatEnv() error = %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "dev.env"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "PORT=8000\n" {
		t.Fatalf("formatted env = %q, want %q", got, "PORT=8000\n")
	}
}

func TestFormatEnvInvalidTemplateReturnsError(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "VALUE={{ .VALUE\n")
	configPath := filepath.Join(dir, "dev.env")
	writeTestFile(t, configPath, "ORIGINAL=value\n")

	defer func() {
		if recovered := recover(); recovered != nil {
			t.Errorf("formatEnv() panicked instead of returning an error: %v", recovered)
		}
	}()

	if err := formatEnv(dir, "dev"); err == nil {
		t.Fatal("formatEnv() error = nil, want template parse error")
	}

	got, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ORIGINAL=value\n" {
		t.Fatalf("config after parse error = %q, want original content", got)
	}
}

func TestFormatEnvRenderErrorDoesNotOverwriteExistingFile(t *testing.T) {
	dir := t.TempDir()
	templatePath := filepath.Join(dir, "_template.env")
	configPath := filepath.Join(dir, "dev.env")
	writeTestFile(t, templatePath, "VALUE={{ df .MISSING 123 }}\n")
	writeTestFile(t, configPath, "ORIGINAL=value\n")

	if err := formatEnv(dir, "dev"); err == nil {
		t.Fatal("formatEnv() error = nil, want template execution error")
	}

	got, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ORIGINAL=value\n" {
		t.Fatalf("config after render error = %q, want original content", got)
	}
}

func TestFormatEnvPreservesExistingPermissions(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "dev.env")
	writeTestFile(t, filepath.Join(dir, "_template.env"), "STAGE={{ .STAGE }}\n")
	writeTestFile(t, configPath, "STAGE=dev\n")
	if err := os.Chmod(configPath, 0600); err != nil {
		t.Fatal(err)
	}

	if err := formatEnv(dir, "dev"); err != nil {
		t.Fatalf("formatEnv() error = %v", err)
	}

	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("config permissions = %o, want 600", got)
	}
}

func TestReadConfigFileDoesNotCreateAMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.env")

	got, err := readConfigFile(path)
	if err != nil {
		t.Fatalf("readConfigFile() error = %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("readConfigFile() = %#v, want empty config", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("reading a missing stage file created it (stat err = %v)", err)
	}
}

func TestRenderStageReportsKeyChangesWithoutValues(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "A={{ .A }}\nB={{ df .B \"new\" }}\nC={{ df .C \"c\" }}\n")
	writeTestFile(t, filepath.Join(dir, "dev.env"), "A=secret-a\nB=\nOLD=gone\n")

	var out bytes.Buffer
	if err := renderStage(dir, "dev", false, &out); err != nil {
		t.Fatalf("renderStage() error = %v", err)
	}
	want := filepath.Join(dir, "dev.env") + ": +1 -1 ~1\n  + C\n  - OLD\n  ~ B\n"
	if out.String() != want {
		t.Fatalf("report = %q, want %q", out.String(), want)
	}
	if strings.Contains(out.String(), "secret-a") {
		t.Fatal("report leaked a value")
	}
}

func TestDryRunWritesNothingAndSaysSo(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "A={{ df .A \"x\" }}\n")
	stage := filepath.Join(dir, "prod.env")
	writeTestFile(t, stage, "A=\nOLD=1\n")

	var out bytes.Buffer
	if err := renderStage(dir, "prod", true, &out); err != nil {
		t.Fatalf("renderStage() error = %v", err)
	}
	if !strings.HasPrefix(out.String(), stage+": +0 -1 ~1 (dry run)\n") || !strings.Contains(out.String(), "  - OLD\n") {
		t.Fatalf("dry-run report = %q", out.String())
	}
	if got, _ := os.ReadFile(stage); string(got) != "A=\nOLD=1\n" {
		t.Fatalf("dry run changed the stage file: %q", got)
	}
}

func TestDryRunOnAMissingStageCreatesNothing(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "A={{ df .A \"x\" }}\n")

	if err := renderStage(dir, "prod", true, &bytes.Buffer{}); err != nil {
		t.Fatalf("renderStage() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "prod.env")); !os.IsNotExist(err) {
		t.Fatalf("dry run created the stage file (stat err = %v)", err)
	}
}

func TestANewStageFileIsPrivate(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "A={{ df .A \"x\" }}\n")

	if err := renderStage(dir, "prod", false, &bytes.Buffer{}); err != nil {
		t.Fatalf("renderStage() error = %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "prod.env"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("new stage file mode = %o, want 600 (it holds secrets)", got)
	}
}

func TestTheWriteLeavesNoTempFileBehind(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "A={{ df .A \"x\" }}\n")
	writeTestFile(t, filepath.Join(dir, "dev.env"), "A=1\n")

	if err := renderStage(dir, "dev", false, &bytes.Buffer{}); err != nil {
		t.Fatalf("renderStage() error = %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !reflect.DeepEqual(names, []string{"_template.env", "dev.env"}) {
		t.Fatalf("files after render = %v", names)
	}
}

func TestStageLinesWithExportKeepTheirValue(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "_template.env"), "A={{ .A }}\nB={{ df .B \"d\" }}\n")
	writeTestFile(t, filepath.Join(dir, "prod.env"), "export A=kept\nexport  B = also\n")

	var out bytes.Buffer
	if err := renderStage(dir, "prod", true, &out); err != nil {
		t.Fatalf("renderStage() error = %v", err)
	}
	// `export KEY=` is the same key as `KEY=`: nothing is removed or changed.
	if want := filepath.Join(dir, "prod.env") + ": +0 -0 ~0 (dry run)\n"; out.String() != want {
		t.Fatalf("report = %q, want %q", out.String(), want)
	}
	if err := renderStage(dir, "prod", false, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "prod.env")); string(got) != "A=kept\nB=also\n" {
		t.Fatalf("rendered = %q", got)
	}
}

func TestLinesThatAreNotKeyValuePairsAreSkipped(t *testing.T) {
	got, _ := parseEnv("export\nmy-key=1\n9X=2\nOK=3\n")
	if !reflect.DeepEqual(got, map[string]string{"OK": "3"}) {
		t.Fatalf("parseEnv() = %#v", got)
	}
}
