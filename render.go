package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"text/template"
)

var keyLine = regexp.MustCompile(`^(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=(.*)$`)

func defaultFunc(value any, fallback string) string {
	if stringValue, ok := value.(string); ok && stringValue != "" {
		return stringValue
	}
	return fallback
}

// parseEnv returns the KEY=value pairs of an env file and the keys in file order.
// Comments, blank lines and lines that are not KEY=value are skipped; an `export `
// prefix is the same key; the last value of a key wins.
func parseEnv(text string) (map[string]string, []string) {
	config := make(map[string]string)
	var order []string
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if len(line) == 0 || strings.HasPrefix(line, "#") {
			continue
		}
		m := keyLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		key := m[1]
		if _, seen := config[key]; !seen {
			order = append(order, key)
		}
		config[key] = strings.TrimSpace(m[2])
	}
	return config, order
}

// renderStage renders one stage and reports the keys it adds, removes and changes
// (names only, never values). With dryRun nothing is written.
func renderStage(envDir, stage string, dryRun bool, out io.Writer) error {
	configPath := filepath.Join(envDir, stage+".env")
	templatePath := filepath.Join(envDir, "_template.env")

	templateContent, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("failed to read template file: %w", err)
	}

	oldContent, err := os.ReadFile(configPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("cannot read %s (%s); chown it to the user that renders it", configPath, ownerNote(configPath))
		}
		return fmt.Errorf("failed to read config file: %w", err)
	}
	oldConfig, oldOrder := parseEnv(string(oldContent))

	tmpl, err := template.New("env").Option("missingkey=zero").Funcs(template.FuncMap{
		"df": defaultFunc,
	}).Parse(string(templateContent))
	if err != nil {
		return fmt.Errorf("failed to parse template file: %w; %s left untouched", err, configPath)
	}

	var output bytes.Buffer
	if err := tmpl.Execute(&output, oldConfig); err != nil {
		return fmt.Errorf("failed to execute template: %w; %s left untouched", err, configPath)
	}

	newConfig, newOrder := parseEnv(output.String())
	added, removed, changed := keyChanges(oldConfig, oldOrder, newConfig, newOrder)
	note := ""
	if dryRun {
		note = " (dry run)"
	}
	fmt.Fprintf(out, "%s: +%d -%d ~%d%s\n", configPath, len(added), len(removed), len(changed), note)
	for _, group := range []struct {
		sign string
		keys []string
	}{{"+", added}, {"-", removed}, {"~", changed}} {
		for _, k := range group.keys {
			fmt.Fprintf(out, "  %s %s\n", group.sign, k)
		}
	}

	if dryRun {
		return nil
	}
	if err := writeAtomic(configPath, output.Bytes()); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}
	return nil
}

// keyChanges names the keys a render adds, removes and changes, each in file order.
func keyChanges(oldConfig map[string]string, oldOrder []string, newConfig map[string]string, newOrder []string) (added, removed, changed []string) {
	for _, k := range newOrder {
		old, ok := oldConfig[k]
		switch {
		case !ok:
			added = append(added, k)
		case old != newConfig[k]:
			changed = append(changed, k)
		}
	}
	for _, k := range oldOrder {
		if _, ok := newConfig[k]; !ok {
			removed = append(removed, k)
		}
	}
	return added, removed, changed
}

// writeAtomic replaces path in one rename. An existing file keeps its mode, owner and
// group (a render run with sudo must not hand the deploy user's file to root); a new
// file is 0600, since stage files hold secrets.
func writeAtomic(path string, data []byte) error {
	info, statErr := os.Stat(path)
	tmp, err := os.CreateTemp(filepath.Dir(path), ".fenv-")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	mode := fs.FileMode(0600)
	if statErr == nil {
		mode = info.Mode().Perm()
	}
	if err := tmp.Chmod(mode); err != nil {
		return fail(err)
	}
	if statErr == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			// A no-op for the owner itself; another user's file needs root, else an error and no change.
			if err := tmp.Chown(int(st.Uid), int(st.Gid)); err != nil {
				return fail(err)
			}
		}
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// ownerNote names the file's owner and the user running fenv, for a permission error.
func ownerNote(path string) string {
	me := "unknown"
	if u, err := user.Current(); err == nil {
		me = u.Username
	}
	owner := "unknown"
	if info, err := os.Stat(path); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			owner = strconv.Itoa(int(st.Uid))
			if u, err := user.LookupId(owner); err == nil {
				owner = u.Username
			}
		}
	}
	return fmt.Sprintf("owner %s, running as %s", owner, me)
}
