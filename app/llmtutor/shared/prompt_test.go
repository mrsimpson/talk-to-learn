package shared

// WHY: the tutor prompt is a file the learner tunes (Key Decisions, 2026-12-22): the scenario
// prompt renders from a template over a small, documented placeholder set, and the shipped
// example (prompts/tutor.example.md) is the built-in prompt expressed as that template. These pins
// guard the mechanism — substitution, unknown-placeholder validation, and the example's promise
// that an unedited copy behaves exactly like the built-in prompt.

import (
	"os"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the MVP pair every prompt test anchors; the codes key the wire's bilingual fields.
var examplePair = Pair{MotherTongue: "English", TargetLanguage: "German", MotherTongueCode: "en", TargetLanguageCode: "de"}

// WHY: the shipped example is the default the app renders when no file is configured, so an
// unedited copy must produce byte-identical prompts — for a populated difficulty, a rejected
// target and an empty difficulty alike. This is the drift guard between the file and the code.
func TestExampleTemplateRendersTheBuiltInPrompt(t *testing.T) {
	raw, err := os.ReadFile("../../../prompts/tutor.example.md")
	if err != nil {
		t.Fatalf("read the example template: %v", err)
	}
	tmpl := string(raw)
	cases := []struct {
		name     string
		d        session.Difficulty
		rejected string
	}{
		{"level, cap and known words", session.Difficulty{Level: "A1", MaxSentenceWords: 6, Vocabulary: []string{"brot", "kaufen"}}, ""},
		{"a rejected target", session.Difficulty{Level: "A1", MaxSentenceWords: 6}, "Ich möchte heute ein ganz frisches Brot kaufen"},
		{"no difficulty at all", session.Difficulty{}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RenderScenario(tmpl, examplePair, c.d, c.rejected)
			want := scenarioPrompt(examplePair, c.d, c.rejected)
			if got != want {
				at := firstDiff(got, want)
				t.Errorf("the example template renders differently from the built-in prompt\nfirst difference at byte %d:\n got: …%q…\nwant: …%q…", at, around(got, at), around(want, at))
			}
		})
	}
}

// WHY: every placeholder resolves to its value — the display names and codes from the pair, the
// difficulty guidance and the regeneration hint from the request — and none is left behind.
func TestRenderScenarioSubstitutesEveryPlaceholder(t *testing.T) {
	tmpl := "MT={{mother_tongue}} TL={{target_language}} MC={{mother_tongue_code}} TC={{target_language_code}} D={{difficulty}}R={{regeneration}}"
	d := session.Difficulty{Level: "B1", MaxSentenceWords: 9, Vocabulary: []string{"haus", "kaufen"}}
	got := RenderScenario(tmpl, examplePair, d, "zu langer satz")
	for _, want := range []string{
		"MT=English", "TL=German", "MC=en", "TC=de",
		"D=" + difficultyGuidance(d),
		"R=" + regenerationGuidance("zu langer satz"),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered = %q, want it to carry %q", got, want)
		}
	}
	if strings.Contains(got, "{{") {
		t.Errorf("rendered = %q, want no placeholder left", got)
	}
}

// WHY: substituted values are inserted verbatim — a rejected target that itself carries
// placeholder syntax must not be re-scanned and rewritten; dynamic content is never a template.
func TestRenderScenarioDoesNotResubstituteDynamicContent(t *testing.T) {
	got := RenderScenario("R={{regeneration}}", examplePair, session.Difficulty{}, "{{mother_tongue}}")
	if want := "R=" + regenerationGuidance("{{mother_tongue}}"); got != want {
		t.Errorf("rendered = %q, want %q (the rejected target must be inserted verbatim)", got, want)
	}
}

func TestValidateScenarioTemplateAcceptsTheKnownPlaceholders(t *testing.T) {
	tmpl := "{{mother_tongue}} {{target_language}} {{mother_tongue_code}} {{target_language_code}} {{difficulty}} {{regeneration}} plain text"
	if err := ValidateScenarioTemplate(tmpl); err != nil {
		t.Errorf("ValidateScenarioTemplate(%q) = %v, want nil", tmpl, err)
	}
}

func TestValidateScenarioTemplateAcceptsTextWithoutPlaceholders(t *testing.T) {
	if err := ValidateScenarioTemplate("plain prose, no braces at all"); err != nil {
		t.Errorf("ValidateScenarioTemplate(plain) = %v, want nil", err)
	}
}

// WHY: a typo'd placeholder reaches the model as literal braces and silently degrades the turn,
// so validation names the unknown token and the known set instead — the run fails visibly at
// startup, not confusingly at the first answer.
func TestValidateScenarioTemplateRejectsAnUnknownPlaceholder(t *testing.T) {
	err := ValidateScenarioTemplate("Hello {{target}} and {{difficulty}}")
	if err == nil {
		t.Fatal("ValidateScenarioTemplate with an unknown placeholder = nil, want an error")
	}
	if !strings.Contains(err.Error(), "{{target}}") {
		t.Errorf("error = %q, want it to name the unknown placeholder {{target}}", err)
	}
}

// WHY: the scenario system prompt comes from the configured template when there is one and from
// the built-in prompt when there is not; the judge path keeps its built-in form either way.
func TestBuildMessagesUsesTheConfiguredScenarioTemplate(t *testing.T) {
	tmpl := "L={{target_language}} D={{difficulty}}END"
	req := session.LLMRequest{Transcript: "Ich möchte ein Brot kaufen.", Difficulty: session.Difficulty{Level: "A1"}}
	msgs := BuildMessages(examplePair, tmpl, req)
	if len(msgs) == 0 || msgs[0].Role != "system" {
		t.Fatalf("first message = %+v, want a system message", msgs)
	}
	if want := "L=German D=" + difficultyGuidance(req.Difficulty) + "END"; msgs[0].Content != want {
		t.Errorf("system prompt = %q, want %q", msgs[0].Content, want)
	}
}

func TestBuildMessagesWithoutATemplateUsesTheBuiltInPrompt(t *testing.T) {
	req := session.LLMRequest{Transcript: "Ich möchte ein Brot kaufen."}
	msgs := BuildMessages(examplePair, "", req)
	if want := scenarioPrompt(examplePair, req.Difficulty, req.RejectedTarget); msgs[0].Content != want {
		t.Errorf("system prompt with an empty template = %q, want the built-in prompt %q", msgs[0].Content, want)
	}
}

func TestBuildMessagesJudgePathIgnoresTheScenarioTemplate(t *testing.T) {
	req := session.LLMRequest{Transcript: "Ich möchte ein Brot kaufen.", Target: "Ich möchte ein Brot kaufen."}
	msgs := BuildMessages(examplePair, "custom {{target_language}}", req)
	if want := judgePromptFor(examplePair); msgs[0].Content != want {
		t.Errorf("judge system prompt = %q, want the built-in judge prompt (the scenario template must not touch it)", msgs[0].Content)
	}
}

func firstDiff(a, b string) int {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

func around(s string, at int) string {
	lo := at - 30
	if lo < 0 {
		lo = 0
	}
	hi := at + 40
	if hi > len(s) {
		hi = len(s)
	}
	return s[lo:hi]
}
