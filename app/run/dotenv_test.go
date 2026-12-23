package run

// WHY: the loader's contract — the precedence real environment > .env.local > .env, the
// fill-unset-only rule, the file format and the tracked-file warning that never leaks a value.

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseEnvFile(t *testing.T) {
	data := "# a comment\n\n" +
		"PLAIN=value\n" +
		"  SPACED_KEY  =  padded value  \n" +
		"DOUBLE=\"double quoted\"\n" +
		"SINGLE='single quoted'\n" +
		"export EXPORTED=yes\n" +
		"MIXED=\"not closed'\n" +
		"EMPTY=\n" +
		"no equals sign here\n" +
		"=novalue\n" +
		"HASH=a#b\n"
	want := map[string]string{
		"PLAIN":      "value",
		"SPACED_KEY": "padded value",
		"DOUBLE":     "double quoted",
		"SINGLE":     "single quoted",
		"EXPORTED":   "yes",
		"MIXED":      "\"not closed'",
		"EMPTY":      "",
		"HASH":       "a#b",
	}
	got, dups := parseEnvFile([]byte(data))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseEnvFile = %#v, want %#v", got, want)
	}
	if len(dups) != 0 {
		t.Errorf("dups = %v, want none: every key appears once", dups)
	}
}

// WHY: a key set twice is reported, not resolved — the loader refuses the file. The first value
// stays in the map (irrelevant, the caller never applies a duplicated file); the duplicate is
// named once however often it appears.
func TestParseEnvFileReportsDuplicates(t *testing.T) {
	got, dups := parseEnvFile([]byte("A=1\nB=2\nA=3\nA=4\nB=5\n"))
	if !reflect.DeepEqual(got, map[string]string{"A": "1", "B": "2"}) {
		t.Errorf("parseEnvFile = %#v, want the first values kept", got)
	}
	if !reflect.DeepEqual(dups, []string{"A", "B"}) {
		t.Errorf("dups = %v, want [A B] — each duplicated key named once, in order", dups)
	}
}

// WHY: the loader writes the process environment, so each test registers the variables with
// t.Setenv (which restores them) and then unsets them to start from "not set".
func unset(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		t.Setenv(n, "")
		if err := os.Unsetenv(n); err != nil {
			t.Fatal(err)
		}
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDotEnvFillsUnsetVariables(t *testing.T) {
	dir := t.TempDir()
	unset(t, "TTL_T_ONLY_ENV")
	writeFile(t, dir, ".env", "TTL_T_ONLY_ENV=from-env\n")

	if _, err := LoadDotEnv(dir); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("TTL_T_ONLY_ENV"); got != "from-env" {
		t.Errorf("TTL_T_ONLY_ENV = %q, want from-env", got)
	}
}

// WHY: the precedence pin — a variable in both files resolves to the .env.local value, because
// .env.local loads first and the fill-unset-only rule makes .env skip what is already set.
func TestLoadDotEnvLocalWinsOverEnv(t *testing.T) {
	dir := t.TempDir()
	unset(t, "TTL_T_BOTH", "TTL_T_LOCAL_ONLY", "TTL_T_ENV_ONLY")
	writeFile(t, dir, ".env", "TTL_T_BOTH=from-env\nTTL_T_ENV_ONLY=env-only\n")
	writeFile(t, dir, ".env.local", "TTL_T_BOTH=from-local\nTTL_T_LOCAL_ONLY=local-only\n")

	if _, err := LoadDotEnv(dir); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"TTL_T_BOTH":       "from-local",
		"TTL_T_LOCAL_ONLY": "local-only",
		"TTL_T_ENV_ONLY":   "env-only",
	} {
		if got := os.Getenv(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestLoadDotEnvRealEnvironmentWins(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TTL_T_REAL", "from-shell")
	t.Setenv("TTL_T_REAL_EMPTY", "")
	writeFile(t, dir, ".env", "TTL_T_REAL=from-env\nTTL_T_REAL_EMPTY=from-env\n")
	writeFile(t, dir, ".env.local", "TTL_T_REAL=from-local\n")

	if _, err := LoadDotEnv(dir); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("TTL_T_REAL"); got != "from-shell" {
		t.Errorf("TTL_T_REAL = %q, want from-shell: a file must never overwrite a set variable", got)
	}
	// WHY: a variable that is set but empty is still set — the loader tests presence, not value.
	if got := os.Getenv("TTL_T_REAL_EMPTY"); got != "" {
		t.Errorf("TTL_T_REAL_EMPTY = %q, want it to stay empty", got)
	}
}

func TestLoadDotEnvMissingFilesAreFine(t *testing.T) {
	warnings, err := LoadDotEnv(t.TempDir())
	if err != nil {
		t.Fatalf("missing files must not be an error: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

func TestLoadDotEnvSkipsMalformedLines(t *testing.T) {
	dir := t.TempDir()
	unset(t, "TTL_T_AFTER_BAD")
	writeFile(t, dir, ".env", "this line has no equals sign\nTTL_T_AFTER_BAD=ok\n")

	if _, err := LoadDotEnv(dir); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("TTL_T_AFTER_BAD"); got != "ok" {
		t.Errorf("TTL_T_AFTER_BAD = %q, want ok", got)
	}
}

// WHY: a key set twice in one file is a contradiction the loader cannot resolve silently — the
// map's last-wins rule would shadow the first value without a trace (a real bug: an empty
// template slot shadowed a configured level, and the run practised at the wrong difficulty).
// The run fails at startup, naming the file and the key, and applies nothing from the file.
func TestLoadDotEnvErrorsOnDuplicateKeys(t *testing.T) {
	dir := t.TempDir()
	unset(t, "TTL_T_DUP", "TTL_T_DUP_OTHER")
	writeFile(t, dir, ".env", "TTL_T_DUP=first\nTTL_T_DUP_OTHER=also-there\nTTL_T_DUP=second\n")

	_, err := LoadDotEnv(dir)
	if err == nil || !strings.Contains(err.Error(), ".env") || !strings.Contains(err.Error(), "TTL_T_DUP") {
		t.Fatalf("LoadDotEnv = %v, want an error naming .env and TTL_T_DUP", err)
	}
	if got := os.Getenv("TTL_T_DUP"); got != "" {
		t.Errorf("TTL_T_DUP = %q, want unset: a duplicated file is not applied at all", got)
	}
	if got := os.Getenv("TTL_T_DUP_OTHER"); got != "" {
		t.Errorf("TTL_T_DUP_OTHER = %q, want unset: the whole file is refused, not just the key", got)
	}
}

// WHY: the hook that runs the tests exports GIT_INDEX_FILE and friends; the temp repository
// must not inherit them or git would act on the real repository.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestLoadDotEnvWarnsAboutTrackedFile(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	dir := t.TempDir()
	unset(t, "TTL_T_SECRET")
	gitIn(t, dir, "init", "-q")
	writeFile(t, dir, ".env", "TTL_T_SECRET=hunter2-top-secret\n")
	writeFile(t, dir, ".env.local", "TTL_T_OTHER=also-secret\n")
	gitIn(t, dir, "add", ".env")

	warnings, err := LoadDotEnv(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %v, want exactly one (only .env is tracked)", warnings)
	}
	want := "talk-to-learn: warning: .env is tracked by git; it should be gitignored"
	if warnings[0] != want {
		t.Errorf("warning = %q, want %q", warnings[0], want)
	}
	for _, w := range warnings {
		if strings.Contains(w, "hunter2") || strings.Contains(w, "also-secret") {
			t.Errorf("a warning leaked a file's content: %q", w)
		}
	}
}

func TestLoadDotEnvNoWarningForUntrackedFile(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	writeFile(t, dir, ".env", "TTL_T_UNTRACKED=1\n")
	unset(t, "TTL_T_UNTRACKED")

	warnings, err := LoadDotEnv(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none for an untracked file", warnings)
	}
}

func TestLoadDotEnvNoWarningOutsideARepository(t *testing.T) {
	dir := t.TempDir()
	unset(t, "TTL_T_NOREPO")
	writeFile(t, dir, ".env", "TTL_T_NOREPO=1\n")

	warnings, err := LoadDotEnv(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none when the repository check cannot run", warnings)
	}
}
