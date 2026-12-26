package shared

// WHY: the tutor prompt is a file the learner tunes (Key Decisions, 2026-12-22): the scenario
// prompt renders from a template over a small, documented placeholder set, and the built-in default
// is that same template embedded from tutor.md — one source, so the default and the learner's
// starting point cannot drift. These pins guard the mechanism — substitution, unknown-placeholder
// validation, and the embedded default rendering a complete, valid prompt.

import (
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the MVP pair every prompt test anchors; the codes key the wire's bilingual fields.
var examplePair = Pair{MotherTongue: "English", TargetLanguage: "German", MotherTongueCode: "en", TargetLanguageCode: "de"}

// WHY: the embedded tutor.md is the single source of the built-in prompt — there is no second copy
// to drift from — so this pin guards the file itself: it stays a valid template, and rendering it
// fills the pair, the difficulty and the regeneration hint and leaves no placeholder behind. A
// corrupted edit to the default fails here, not in a live turn.
func TestDefaultTutorTemplateRendersTheBuiltInPrompt(t *testing.T) {
	if err := ValidateScenarioTemplate(defaultTutorTemplate); err != nil {
		t.Fatalf("the embedded default template is not valid: %v", err)
	}
	rejected := "Ich möchte heute ein ganz frisches Brot kaufen"
	got := RenderScenario(defaultTutorTemplate, examplePair, session.Difficulty{Level: "A1", MaxSentenceWords: 6}, rejected)
	for _, want := range []string{
		"strict German tutor",
		"mother tongue is English",
		"whose en key",
		"whose de key",
		"CEFR level A1",
		"at most 6 words",
		rejected,
		"verdict", "guidance", "translation",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the built-in prompt is missing %q", want)
		}
	}
	if strings.Contains(got, "{{") {
		t.Errorf("the built-in prompt = %q, want no placeholder left", got)
	}
}

// WHY: every placeholder resolves to its value — the display names and codes from the pair, the
// difficulty guidance and the regeneration hint from the request — and none is left behind.
func TestRenderScenarioSubstitutesEveryPlaceholder(t *testing.T) {
	tmpl := "MT={{mother_tongue}} TL={{target_language}} MC={{mother_tongue_code}} TC={{target_language_code}} D={{difficulty}}R={{regeneration}}"
	d := session.Difficulty{Level: "B1", MaxSentenceWords: 9}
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

// WHY: a learner who saw only the meaning cannot be held to the exact wording, and a tuned prompt
// file knows nothing of cued sentences, so the request must say it outside the template.
func TestBuildMessagesSaysWhenTheLearnerSawOnlyTheMeaning(t *testing.T) {
	req := session.LLMRequest{Transcript: "Ich nehme einen Tee", Recall: "Ich möchte bitte einen Tee."}
	for name, tmpl := range map[string]string{"built-in": "", "custom": "custom {{target_language}}"} {
		system := BuildMessages(examplePair, tmpl, req)[0].Content
		for _, want := range []string{`"Ich möchte bitte einen Tee."`, "saw only its English meaning", "any correct German wording with the same meaning"} {
			if !strings.Contains(system, want) {
				t.Errorf("%s: system = %q, want it to carry %q", name, system, want)
			}
		}
		req := req
		req.Recall = ""
		if got := BuildMessages(examplePair, tmpl, req)[0].Content; strings.Contains(got, "saw only") {
			t.Errorf("%s: system = %q, want no recall note for a shown sentence", name, got)
		}
	}
}

func TestDefaultPromptKeepsTheNextSentenceOutOfTheGuidance(t *testing.T) {
	if !strings.Contains(defaultTutorTemplate, "guidance must never contain the next sentence in {{target_language}}") {
		t.Error("the default prompt lets the guidance give the next sentence away")
	}
}

// WHY: the focus must reach a tuned prompt too, in words a model can act on, and never the judge.
func TestBuildMessagesCarriesTheFocusOutsideTheTemplate(t *testing.T) {
	for category, plain := range map[string]string{
		"word-order": "where the words stand", "agreement": "agree with each other",
		"verb-form": "form of verbs", "noun-form": "form of nouns", "function-word": "articles and prepositions",
	} {
		req := session.LLMRequest{Transcript: "hallo", Focus: category}
		for name, tmpl := range map[string]string{"built-in": "", "custom": "custom {{target_language}}"} {
			system := BuildMessages(examplePair, tmpl, req)[0].Content
			// WHY: the built-in prompt lists the categories for the verdict, so only the added
			// text is searched for the name.
			note := strings.TrimPrefix(system, BuildMessages(examplePair, tmpl, session.LLMRequest{Transcript: "hallo"})[0].Content)
			for _, want := range []string{plain, "natural reason to use", "Do not name", "exercise"} {
				if !strings.Contains(system, want) {
					t.Errorf("%s, %s: system = %q, want it to carry %q", category, name, system, want)
				}
			}
			if strings.Contains(note, category) {
				t.Errorf("%s, %s: system = %q, want plain words, not the category name", category, name, system)
			}
		}
		req.Target = "Ich gehe."
		if got := BuildMessages(examplePair, "", req)[0].Content; strings.Contains(got, plain) {
			t.Errorf("judge = %q, want no focus", got)
		}
	}
	for _, none := range []string{"", "word-choice", "nonsense"} {
		got := BuildMessages(examplePair, "custom", session.LLMRequest{Transcript: "hallo", Focus: none})[0].Content
		if got != "custom" {
			t.Errorf("focus %q: system = %q, want no text", none, got)
		}
	}
}
