package run

// WHY: a leading ~ is the shell's shorthand for the home directory. The shell expands it for an
// export, but a .env value or a quoted flag never passes through a shell, so the resolvers expand
// it themselves — the literal-~ bug this pins made MODELS_DIR=~/models send the app to download
// hundreds of megabytes into a folder literally named "~" instead of reusing the configured one.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// WHY: an empty path is the built-in prompt — read nowhere, validated by no one, no error.
func TestLoadScenarioPromptEmptyPathIsTheBuiltIn(t *testing.T) {
	got, err := loadScenarioPrompt("")
	if err != nil || got != "" {
		t.Errorf("loadScenarioPrompt(\"\") = %q, %v; want \"\", nil", got, err)
	}
}

// WHY: the tuned prompt is read verbatim when the file is valid, and ~ expands to the home
// directory — the same rule the model dir and the engine binary follow.
func TestLoadScenarioPromptReadsAndExpandsTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	content := "You are a strict {{target_language}} tutor. {{difficulty}}"
	if err := os.WriteFile(filepath.Join(home, "tutor.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadScenarioPrompt("~/tutor.md")
	if err != nil {
		t.Fatalf("loadScenarioPrompt(~/tutor.md) = %v, want the file's content", err)
	}
	if got != content {
		t.Errorf("loadScenarioPrompt = %q, want %q", got, content)
	}
}

// WHY: a missing file or an unknown placeholder ends the run visibly — the error names the path
// and, for a typo, the placeholder — instead of a confused first answer mid-conversation.
func TestLoadScenarioPromptFailsVisibly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if _, err := loadScenarioPrompt("~/missing.md"); err == nil {
		t.Error("loadScenarioPrompt on a missing file = nil, want a visible error")
	} else if !strings.Contains(err.Error(), "missing.md") {
		t.Errorf("error = %q, want it to name the path", err)
	}

	if err := os.WriteFile(filepath.Join(home, "typo.md"), []byte("Hello {{target}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := loadScenarioPrompt("~/typo.md")
	if err == nil {
		t.Fatal("loadScenarioPrompt with an unknown placeholder = nil, want a visible error")
	}
	if !strings.Contains(err.Error(), "{{target}}") {
		t.Errorf("error = %q, want it to name the unknown placeholder", err)
	}
}

// WHY: the speaker voices both languages of the pair — the guidance in the mother tongue, the
// practice sentence in the target — so a voice map missing one of the codes is a run that would
// fail at its first spoken turn; the gate names the language and the variable that configures the
// voice instead. The empty map is the keyboard-only session, which the caller skips.
func TestVoicesForPair(t *testing.T) {
	if err := voicesForPair(map[string]string{"de": "v-de", "es": "v-es"}, "German", "de", "Spanish", "es"); err != nil {
		t.Errorf("voicesForPair with both voices = %v, want nil", err)
	}
	err := voicesForPair(map[string]string{"de": "v-de"}, "German", "de", "Spanish", "es")
	if err == nil || !strings.Contains(err.Error(), "Spanish") || !strings.Contains(err.Error(), "es") || !strings.Contains(err.Error(), "TTS_VOICE_ES") {
		t.Errorf("voicesForPair without the target voice = %v, want an error naming Spanish, its code and TTS_VOICE_ES", err)
	}
	err = voicesForPair(map[string]string{"es": "v-es"}, "German", "de", "Spanish", "es")
	if err == nil || !strings.Contains(err.Error(), "German") || !strings.Contains(err.Error(), "TTS_VOICE_DE") {
		t.Errorf("voicesForPair without the mother-tongue voice = %v, want an error naming German and TTS_VOICE_DE", err)
	}
}

// WHY: the pair is configuration and the learner writes ISO codes (de, es) — the engines' own
// language — while the prompts and the panel speak display names; the resolver accepts either, so
// MOTHER_TONGUE=German and MOTHER_TONGUE=de land on the same pair. A value that is neither fails
// visibly and lists both forms, because a typo should teach the spelling.
func TestResolveLanguageAcceptsNamesAndCodes(t *testing.T) {
	for _, c := range []struct{ in, wantName, wantCode string }{
		{"German", "German", "de"},
		{"de", "German", "de"},
		{"DE", "German", "de"},
		{"Spanish", "Spanish", "es"},
		{"es", "Spanish", "es"},
		{"English", "English", "en"},
		{"en", "English", "en"},
		{"Turkish", "Turkish", "tr"},
	} {
		name, code, err := resolveLanguage(c.in)
		if err != nil || name != c.wantName || code != c.wantCode {
			t.Errorf("resolveLanguage(%q) = %q, %q, %v; want %q, %q, nil", c.in, name, code, err, c.wantName, c.wantCode)
		}
	}
	_, _, err := resolveLanguage("Klingon")
	if err == nil || !strings.Contains(err.Error(), "German (de)") || !strings.Contains(err.Error(), "Spanish (es)") {
		t.Errorf("resolveLanguage(\"Klingon\") = %v, want an error listing the known names and codes", err)
	}
}

// WHY: the vocabulary file is a derived view per target language — one database, one file per
// language (vocabulary-de.md, vocabulary-es.md), so switching pairs never overwrites the other
// language's list.
func TestVocabFilePathIsPerLanguage(t *testing.T) {
	if got, want := vocabFilePath("/data/talk-to-learn.db", "es"), "/data/vocabulary-es.md"; got != want {
		t.Errorf("vocabFilePath = %q, want %q", got, want)
	}
}

// WHY: the level is configuration (LEVEL, the -level flag) and every value rides the same gate:
// an unknown CEFR code fails the run visibly — before a store, a program or a request starts —
// rather than ride the seeded profile into the prompt as garbage. A typo in .env must end the
// run here, not surface as a confused first answer.
func TestRunRejectsAnUnknownLevel(t *testing.T) {
	err := Run(Config{Timeout: time.Second, Level: "B9"})
	if err == nil || !strings.Contains(err.Error(), "CEFR") {
		t.Errorf("Run(Config{Level: \"B9\"}) = %v, want the CEFR gate to fail the run visibly", err)
	}
}
