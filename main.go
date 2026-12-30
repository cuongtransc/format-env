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
  fenv --keys <keys_file|-> <env_dir>     fail unless the keys (one per line) and the template's keys
                                          are the same set; names each difference`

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

	switch {
	case *checkTemplate:
		var extra *regexp.Regexp
		if *secretPattern != "" {
			if extra, err = regexp.Compile(*secretPattern); err != nil {
				fmt.Fprintf(stderr, "fenv: --secret-pattern: %v\n", err)
				return exitError
			}
		}
		bad := templateProblems(string(templateContent), extra)
		for _, k := range bad {
			fmt.Fprintf(stdout, "%s: secret-like key must be bare (%s={{ .%s }}) in the template\n", k, k, k)
		}
		if len(bad) > 0 {
			return exitFound
		}
		return 0
	case *keysFile != "":
		keys, err := readKeys(*keysFile, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "fenv: %v\n", err)
			return exitError
		}
		if strings.TrimSpace(strings.Join(keys, "")) == "" {
			// An extractor that matched nothing would report every template key as unused.
			fmt.Fprintln(stderr, "fenv: --keys: no keys given")
			return exitError
		}
		absent := missingKeys(string(templateContent), keys)
		unused := unusedKeys(string(templateContent), keys)
		for _, k := range absent {
			fmt.Fprintf(stdout, "%s: in the key list, not declared in the template\n", k)
		}
		for _, k := range unused {
			fmt.Fprintf(stdout, "%s: in the template, not in the key list\n", k)
		}
		if len(absent)+len(unused) > 0 {
			return exitFound
		}
		return 0
	case *missing != "":
		keys, err := readKeys(*missing, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "fenv: %v\n", err)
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

// readKeys reads one key per line from a file, or from stdin for "-".
func readKeys(name string, stdin io.Reader) ([]string, error) {
	var b []byte
	var err error
	if name == "-" {
		b, err = io.ReadAll(stdin)
	} else {
		b, err = os.ReadFile(name)
	}
	return strings.Split(string(b), "\n"), err
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
