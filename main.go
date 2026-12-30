// Command fenv renders <env_dir>/_template.env into per-stage env files and checks the template.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// version is stamped at build time: -ldflags "-X main.version=<git describe>"
// (mise run build / cli:install); a plain `go build` says dev.
var version = "dev"

// Exit codes: 1 = a check found something (secret-like value, missing key),
// 2 = usage or an error that left the stage file untouched.
const (
	exitFound = 1
	exitError = 2
)

const usage = `Usage:
  fenv --version                          print the version
  fenv [--dry-run] <env_dir> <stages>     render <env_dir>/_template.env into <env_dir>/<stage>.env
  fenv --check-template [--secret-pattern <regexp>] <env_dir>
                                          fail if a secret-like key has a value in the template;
                                          the regexp names more secret-like keys
  fenv --missing <keys_file|-> <env_dir>  list the keys (one per line) the template does not declare
  fenv --keys <keys_file|-> [--check-template …] <env_dir>
                                          fail unless the keys (one per line) and the template's keys
                                          are the same set; with --check-template, both checks run
                                          and every finding is printed`

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("fenv", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.Usage = func() { fmt.Fprintln(stderr, usage) }
	dryRun := fl.Bool("dry-run", false, "report key changes, write nothing")
	checkTemplate := fl.Bool("check-template", false, "only validate the template's secret-like keys")
	missing := fl.String("missing", "", "file of keys to look up in the template (- for stdin)")
	keysFile := fl.String("keys", "", "file of the keys the app reads, compared both ways with the template (- for stdin)")
	secretPattern := fl.String("secret-pattern", "", "regexp of more key names --check-template treats as secret-like")
	showVersion := fl.Bool("version", false, "print the version")
	if err := fl.Parse(args); err != nil {
		return exitError
	}
	if *showVersion {
		fmt.Fprintf(stdout, "fenv %s\n", version)
		return 0
	}
	if fl.NArg() < 1 {
		// No arguments prints the usage and succeeds, as fenv always did (the
		// pre-commit hook entry runs it bare).
		fl.Usage()
		return 0
	}
	envDir := fl.Arg(0)
	templateContent, err := os.ReadFile(filepath.Join(envDir, "_template.env"))
	if err != nil {
		fmt.Fprintf(stderr, "fenv: %v\n", err)
		return exitError
	}

	given := map[string]bool{}
	fl.Visit(func(f *flag.Flag) { given[f.Name] = true })
	// A flag that would be silently ignored is a check the caller believes ran.
	switch {
	case given["secret-pattern"] && !*checkTemplate:
		fmt.Fprintln(stderr, "fenv: --secret-pattern needs --check-template")
		return exitError
	case given["missing"] && (given["keys"] || *checkTemplate):
		fmt.Fprintln(stderr, "fenv: --missing runs alone; use --keys with --check-template")
		return exitError
	}

	tmplPath := filepath.Join(envDir, "_template.env")
	switch {
	case given["keys"] || *checkTemplate:
		found := false
		if given["keys"] {
			keys, err := readKeys(*keysFile, stdin)
			if err != nil {
				fmt.Fprintf(stderr, "fenv: --keys: %v\n", err)
				return exitError
			}
			if len(keys) == 0 {
				// An extractor that matched nothing would report every template key as unused.
				fmt.Fprintln(stderr, "fenv: --keys: no keys given")
				return exitError
			}
			for _, k := range missingKeys(string(templateContent), keys) {
				fmt.Fprintf(stdout, "%s: in the key list, not declared in %s\n", k, tmplPath)
				found = true
			}
			for _, k := range unusedKeys(string(templateContent), keys) {
				fmt.Fprintf(stdout, "%s: set in %s, not in the key list\n", k, tmplPath)
				found = true
			}
		}
		if *checkTemplate {
			var extra *regexp.Regexp
			if *secretPattern != "" {
				if extra, err = regexp.Compile(*secretPattern); err != nil {
					fmt.Fprintf(stderr, "fenv: --secret-pattern: %v\n", err)
					return exitError
				}
			}
			for _, k := range templateProblems(string(templateContent), extra) {
				fmt.Fprintf(stdout, "%s: secret-like key must be bare (%s={{ .%s }}) in the template\n", k, k, k)
				found = true
			}
		}
		if found {
			return exitFound
		}
		return 0
	case given["missing"]:
		keys, err := readKeys(*missing, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "fenv: --missing: %v\n", err)
			return exitError
		}
		absent := missingKeys(string(templateContent), keys)
		for _, k := range absent {
			fmt.Fprintln(stdout, k)
		}
		if len(absent) > 0 {
			return exitFound
		}
		return 0
	}

	if fl.NArg() < 2 || fl.Arg(1) == "" {
		fmt.Fprintln(stderr, "fenv: stages required (e.g. dev,prod)")
		fl.Usage()
		return exitError
	}
	for _, stage := range strings.Split(fl.Arg(1), ",") {
		if stage == "" {
			continue
		}
		if err := renderStage(envDir, stage, *dryRun, stdout); err != nil {
			fmt.Fprintf(stderr, "fenv: %v\n", err)
			return exitError
		}
	}
	return 0
}

// readKeys reads one key per line from a file, or from stdin for "-". Blank lines and
// lines starting with # are skipped.
func readKeys(name string, stdin io.Reader) ([]string, error) {
	var b []byte
	var err error
	if name == "-" {
		b, err = io.ReadAll(stdin)
	} else {
		b, err = os.ReadFile(name)
	}
	var keys []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			keys = append(keys, line)
		}
	}
	return keys, err
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
