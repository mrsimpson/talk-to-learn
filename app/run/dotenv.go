package run

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// WHY: the files in load order. .env.local loads first and the loader only fills what is unset,
// so a variable in both files keeps the .env.local value — the precedence real environment >
// .env.local > .env falls out of one rule instead of a merge step.
var dotEnvFiles = []string{".env.local", ".env"}

// WHY: LoadDotEnv fills the process environment from the gitignored .env.local and .env of dir,
// never overwriting a variable that is already set — a shell export or a CI secret always wins.
// A missing file is fine; only an unexpected I/O failure is an error. The returned warnings name
// files git tracks (a secrets file in the repository) and never carry a file's content; the
// loader prints nothing itself, so no value can reach a log from here.
func LoadDotEnv(dir string) ([]string, error) {
	var present []string
	for _, name := range dotEnvFiles {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("run: read %s: %w", name, err)
		}
		present = append(present, name)
		values, dups := parseEnvFile(data)
		// WHY: a key set twice in one file is a contradiction, not a preference — the last-wins
		// reading silently discards a value the learner wrote, so the file is refused whole and
		// the run names the key. Across the two files the precedence stays the resolution.
		if len(dups) > 0 {
			return nil, fmt.Errorf("run: %s sets %s more than once; a variable may appear only once", name, strings.Join(dups, ", "))
		}
		for key, value := range values {
			// WHY: presence, not value, decides — a variable exported as empty is still set.
			if _, set := os.LookupEnv(key); set {
				continue
			}
			if err := os.Setenv(key, value); err != nil {
				return nil, fmt.Errorf("run: apply %s: %w", name, err)
			}
		}
	}

	var warnings []string
	// WHY: the warning order follows the files' precedence, not the load order, so it reads the
	// same as the documentation (.env first).
	for i := len(present) - 1; i >= 0; i-- {
		if trackedByGit(dir, present[i]) {
			warnings = append(warnings, fmt.Sprintf("talk-to-learn: warning: %s is tracked by git; it should be gitignored", present[i]))
		}
	}
	return warnings, nil
}

// WHY: only a clean "yes, tracked" answer (exit 0) warns. Git missing, no repository around the
// directory, or any other failure is a silent skip — the warning is a courtesy, never a gate.
// The variables that point git at a repository are dropped so the check looks at dir's own
// repository even when the process runs inside a git hook.
func trackedByGit(dir, name string) bool {
	cmd := exec.Command("git", "ls-files", "--error-unmatch", "--", name)
	cmd.Dir = dir
	for _, e := range os.Environ() {
		switch {
		case strings.HasPrefix(e, "GIT_DIR="), strings.HasPrefix(e, "GIT_WORK_TREE="),
			strings.HasPrefix(e, "GIT_INDEX_FILE="), strings.HasPrefix(e, "GIT_PREFIX="):
		default:
			cmd.Env = append(cmd.Env, e)
		}
	}
	return cmd.Run() == nil
}

// WHY: the file format is the plain dotenv subset: KEY=VALUE lines, # comment lines, an optional
// "export " prefix, one layer of matching quotes around the value. A line without "=" or with an
// empty key is skipped, never fatal — one typo must not take the whole configuration down. A key
// set twice is reported, not resolved: the caller refuses the file.
func parseEnvFile(data []byte) (map[string]string, []string) {
	out := map[string]string{}
	var dups []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, found := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !found || key == "" {
			continue
		}
		if _, seen := out[key]; seen {
			if !slices.Contains(dups, key) {
				dups = append(dups, key)
			}
			continue
		}
		out[key] = unquote(strings.TrimSpace(value))
	}
	return out, dups
}

// WHY: the quotes come off only when the same quote opens and closes the value, so a stray or
// mismatched quote stays part of the value instead of silently losing a character.
func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}
