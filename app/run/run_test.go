package run

// WHY: a leading ~ is the shell's shorthand for the home directory. The shell expands it for an
// export, but a .env value or a quoted flag never passes through a shell, so the resolvers expand
// it themselves — the literal-~ bug this pins made MODELS_DIR=~/models send the app to download
// hundreds of megabytes into a folder literally named "~" instead of reusing the configured one.

import (
	"path/filepath"
	"testing"
)

// WHY: HOME is read through os.UserHomeDir, so the test pins it to a fake home and checks the
// expansion against it; t.Setenv restores the real one afterwards. Only a bare ~ or a ~/ prefix
// expands — a ~user home, a plain absolute path and a relative path all pass through untouched.
func TestResolveModelDirExpandsTilde(t *testing.T) {
	t.Setenv("HOME", "/fake/home")
	for _, c := range []struct{ in, want string }{
		{"~/models", filepath.Join("/fake/home", "models")},
		{"~", "/fake/home"},
		{"~other/models", "~other/models"},
		{"/opt/models", "/opt/models"},
		{"models/rel", "models/rel"},
	} {
		got, err := resolveModelDir(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("resolveModelDir(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestResolveDBPathExpandsTilde(t *testing.T) {
	t.Setenv("HOME", "/fake/home")
	got, err := resolveDBPath("~/t2l.db")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/fake/home", "t2l.db"); got != want {
		t.Errorf("resolveDBPath(~/t2l.db) = %q, want %q", got, want)
	}
}

// WHY: the override is a path when it carries a separator, and the binary must be a real path —
// a ~ override has to expand before it reaches exec.
func TestResolveBinaryExpandsTilde(t *testing.T) {
	t.Setenv("HOME", "/fake/home")
	got, err := resolveBinary("~/bin/piper", "piper")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/fake/home", "bin", "piper"); got != want {
		t.Errorf("resolveBinary(~/bin/piper) = %q, want %q", got, want)
	}
}
