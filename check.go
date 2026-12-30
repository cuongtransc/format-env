package main

import (
	"regexp"
	"sort"
	"strings"
)

var (
	secretName = regexp.MustCompile(`(SECRET|TOKEN|PASSWORD|PASSWD|_PASS$|PRIVATE|(^|_)KEY$|API_KEY|MNEMONIC|SEED)`)
	bareAction = regexp.MustCompile(`^\{\{\s*\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}$`)
	// A template line that declares KEY, commented or not: `KEY=` or `# KEY=`.
	declared = regexp.MustCompile(`^(?:#\s*)?(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=`)
)

// templateProblems lists secret-like keys that carry a literal value or a df default
// in the template instead of a bare {{ .KEY }} or nothing. extra, when not nil, names
// further secret-like keys (a project's connection URLs, say).
func templateProblems(tmpl string, extra *regexp.Regexp) []string {
	var problems []string
	for _, line := range strings.Split(tmpl, "\n") {
		m := keyLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || !(secretName.MatchString(m[1]) || (extra != nil && extra.MatchString(m[1]))) {
			continue
		}
		rhs := strings.TrimSpace(m[2])
		if rhs != "" && !bareAction.MatchString(rhs) {
			problems = append(problems, m[1])
		}
	}
	return problems
}

// missingKeys returns, in byte order and without duplicates, the keys the template does
// not declare. A commented `# KEY=` line declares a key that stays unset by default.
func missingKeys(tmpl string, keys []string) []string {
	have := map[string]bool{}
	for _, line := range strings.Split(tmpl, "\n") {
		if m := declared.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			have[m[1]] = true
		}
	}
	seen := map[string]bool{}
	var missing []string
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" || have[k] || seen[k] {
			continue
		}
		seen[k] = true
		missing = append(missing, k)
	}
	sort.Strings(missing)
	return missing
}

// unusedKeys returns, in byte order, the keys the template sets (uncommented `KEY=`
// lines) that are not in keys. A commented `# KEY=` line is documentation and is not
// reported.
func unusedKeys(tmpl string, keys []string) []string {
	want := map[string]bool{}
	for _, k := range keys {
		want[strings.TrimSpace(k)] = true
	}
	seen := map[string]bool{}
	var unused []string
	for _, line := range strings.Split(tmpl, "\n") {
		m := keyLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || want[m[1]] || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		unused = append(unused, m[1])
	}
	sort.Strings(unused)
	return unused
}
