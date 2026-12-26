package shared

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the live model is a reasoning model that burns tokens thinking, so the prompt keeps the
// instruction short and forbids everything except the one JSON object the machine reads. The
// quote sentence exists because a live reply's unescaped German quotes broke the JSON; the
// scenario sentences exist because judging isolated sentences cannot lead a conversation (F1);
// the no-question sentence exists because a live reply ended in a new question that competed
// with the target on a wrong verdict (D2 P3 #4). The pair is anchored from configuration: the
// mother-tongue sentence lets the model recognise a scenario statement in the learner's language
// (F1) and still give the target sentence to practise — the live run of 2026-12-18 showed the
// model doing this by improvisation; anchoring it keeps server drift from losing it. The
// interaction rule (user refinement, same live run) keeps mother-tongue questions about the
// learning process answered instead of "corrected" into a German target — the strict verdict is
// scoped to the target-language practice sentences. The transcript-artifact and perspective-shift
// rules came from the next live run (2026-12-19): the recognizer's case and punctuation are not
// the learner's hand, so they are never corrected; and a line the learner voices for the other
// character is a role mix-up to explain and repeat, not a grammar error to punish.

// WHY: the default prompt is embedded from this one file, so the built-in template and the
// learner's copyable starting point are the same text and cannot drift; a tuned file
// (TUTOR_PROMPT_FILE) overrides it at runtime. The rules above are documented here, not in
// the file, because the file is sent to the model verbatim and must carry no comments.

//go:embed tutor.md
var defaultTutorTemplate string

func scenarioPrompt(cfg Pair, d session.Difficulty, rejectedTarget string) string {
	return RenderScenario(defaultTutorTemplate, cfg, d, rejectedTarget)
}

// WHY: the capability model's constraints shape the reply before it is generated: the level and
// the sentence-length cap anchor the difficulty target the adaptation loop will check the reply
// against. The learned vocabulary is deliberately NOT here — it grew without bound and the learner
// moved it to a file beside the database, so the prompt carries the two stable knobs only. The
// difficulty rides the request (session.Difficulty), so the adapter never imports the learner
// package; a request that carries no difficulty adds nothing to the prompt. The trailing space
// keeps the prompt's one-sentence-per-segment rhythm when this guidance is followed by more.
func difficultyGuidance(d session.Difficulty) string {
	var parts []string
	if d.Level != "" {
		parts = append(parts, "The learner is at CEFR level "+d.Level+".")
	}
	if d.MaxSentenceWords > 0 {
		parts = append(parts, fmt.Sprintf("Keep every sentence you give the learner at most %d words long.", d.MaxSentenceWords))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " ") + " "
}

// WHY: the adaptation loop's bounded regeneration — the request carries the sentence the
// difficulty check rejected, and the model is stateless per call, so without the rejected
// sentence it could not know what was too long. The hint names it and asks for a replacement
// within the target. An empty rejected target — a first attempt — adds nothing.
func regenerationGuidance(rejectedTarget string) string {
	if rejectedTarget == "" {
		return ""
	}
	return "Your previous sentence \"" + rejectedTarget + "\" exceeded the difficulty target and was rejected: " +
		"give a replacement within the difficulty target and keep the scenario going. "
}

// WHY: added outside the template so that a tuned prompt file, which cannot know about cued
// sentences, does not hold a learner who saw only the meaning to the exact wording.
func recallNote(pair Pair, sentence string) string {
	if sentence == "" {
		return ""
	}
	return " The learner was asked for the sentence \"" + sentence + "\" but saw only its " + pair.MotherTongue +
		" meaning, not the sentence: accept any correct " + pair.TargetLanguage + " wording with the same meaning."
}

// WHY: the kind of form in plain words; a category a tutor cannot steer towards has none.
var focusForms = map[string]string{
	"word-order":    "where the words stand in a sentence",
	"agreement":     "making words agree with each other",
	"verb-form":     "the form of verbs, such as person and tense",
	"noun-form":     "the form of nouns, such as number and case",
	"function-word": "small grammatical words such as articles and prepositions",
}

// WHY: added outside the template like the recall note. The learner should meet the form in a
// conversation and not notice a lesson.
func focusNote(pair Pair, category string) string {
	form, ok := focusForms[category]
	if !ok {
		return ""
	}
	return " The learner often makes mistakes in " + pair.TargetLanguage + " with " + form +
		": give them a natural reason to use it in what they say next. Do not name it to the learner " +
		"and do not turn the conversation into an exercise."
}

// WHY: the placeholders are the whole contract between a tuned prompt and the request: the pair
// names and codes the model reads and the wire keys by, and the two machine-derived guidance
// blocks the adaptation loop injects. strings.NewReplacer substitutes in one pass and never
// re-scans a substituted value, so a rejected target that itself carries placeholder syntax is
// inserted verbatim — dynamic content is data, never a template.
func RenderScenario(tmpl string, pair Pair, d session.Difficulty, rejectedTarget string) string {
	return strings.NewReplacer(
		"{{mother_tongue}}", pair.MotherTongue,
		"{{target_language}}", pair.TargetLanguage,
		"{{mother_tongue_code}}", pair.MotherTongueCode,
		"{{target_language_code}}", pair.TargetLanguageCode,
		"{{difficulty}}", difficultyGuidance(d),
		"{{regeneration}}", regenerationGuidance(rejectedTarget),
	).Replace(tmpl)
}

// WHY: the placeholder set the tutor prompt may use — the same six RenderScenario fills.
var scenarioPlaceholders = []string{
	"{{mother_tongue}}", "{{target_language}}",
	"{{mother_tongue_code}}", "{{target_language_code}}",
	"{{difficulty}}", "{{regeneration}}",
}

// WHY: a typo'd placeholder would reach the model as literal braces and silently degrade the
// turn, so validation names every unknown token and lists the known set; the composition root
// calls it at startup, turning a typo into a visible failure before the first turn. A `{{` without
// a closing `}}` is prose, not a placeholder, and is left alone.
var scenarioPlaceholderPattern = regexp.MustCompile(`\{\{[^}]*\}\}`)

func ValidateScenarioTemplate(tmpl string) error {
	known := make(map[string]bool, len(scenarioPlaceholders))
	for _, p := range scenarioPlaceholders {
		known[p] = true
	}
	var unknown []string
	for _, token := range scenarioPlaceholderPattern.FindAllString(tmpl, -1) {
		if !known[token] {
			unknown = append(unknown, token)
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("unknown placeholder(s) %s in the tutor prompt; known placeholders: %s",
			strings.Join(unknown, ", "), strings.Join(scenarioPlaceholders, ", "))
	}
	return nil
}

// WHY: the correction loop's near-miss judge. Where the scenario prompt judges a learner's first
// utterance strictly to surface errors, this prompt judges a REPEAT leniently: the learner is
// retrying a target they were just given, so natural variation — word order, politeness fillers,
// letter case or punctuation the recognizer set artificially — is acceptable and only a real
// grammar, article, word-choice or meaning error is wrong. It returns the verdict and the tutor's
// reaction in one object, because the reaction IS the
// continuation and a near miss must cost a single call. Like the scenario prompt it names the
// configured target language and is tutor-specific; M9's language pack will carry it as data. The
// interaction rule (user refinement, live run 4): a mother-tongue utterance that is not a repeat
// attempt — a question about the language or the practice, a request for another situation — is
// judged an interaction (verdict correct, answered in the reply), so the machine's existing
// judging+correct path speaks the answer and returns to listening instead of trapping the learner
// in a target re-spoken.
func judgePromptFor(cfg Pair) string {
	mt, tl := cfg.MotherTongueCode, cfg.TargetLanguageCode
	return "You are a " + cfg.TargetLanguage + " tutor in a correction loop, judging a learner's REPEATED sentence. " +
		"You are given the target sentence the learner was asked to repeat and the learner's actual repeat. " +
		"Judge whether the repeat is an acceptable, correct rendering of the target. Allow natural variation: " +
		"word order, politeness fillers such as bitte or gern, and differences in letter case or punctuation — " +
		"the transcript comes from speech recognition, which sets case and punctuation artificially — are all " +
		"acceptable. " +
		`Mark the verdict "wrong" only for a real grammar, article, word-choice or meaning error. ` +
		"The learner's mother tongue is " + cfg.MotherTongue + ": if the utterance is not a repeat attempt — a question or comment in " + cfg.MotherTongue + " about the language, the practice, or a request for another situation — it is an interaction, not an error, so mark the verdict \"correct\" and answer it in the feedback, redirecting the practice if the learner asks. " +
		"Your answer is one JSON object with five keys. " +
		`"utterance" is "interaction" for such a question or comment and "attempt" for a repeat. ` +
		`"verdict_category" is "none". ` +
		`"verdict" is "correct" or "wrong". ` +
		`"guidance"."feedback" is your reaction: a short message that continues the practice or answers the learner when the verdict is correct, written for the ` + cfg.MotherTongue + ` learner — its ` + mt + ` key is what the tutor speaks and its ` + tl + ` key is the same content for the interface. The other guidance fields and all of "translation" stay empty: the machine re-speaks the target itself when the verdict is wrong. ` +
		"Respond with exactly one compact single-line JSON object and nothing else — no prose, no code fences. " +
		"Inside the JSON strings, escape every ASCII double quote as \\\" and never use typographic quotes. Keep the feedback short."
}

// WHY: the language pair is configuration the prompts and the schema anchor (Key Decisions,
// 2026-12-18): display names read well to the model, ISO 639-1 codes key the wire's bilingual
// fields, so the prompt, the schema and the decoder must agree on the same pair.
type Pair struct {
	MotherTongue       string
	TargetLanguage     string
	MotherTongueCode   string
	TargetLanguageCode string
}

type Message struct {
	Role    string
	Content string
}

// WHY: the judge request and the scenario turn ask different questions of the model — "is this
// repeat an acceptable rendering of the target?" versus "react to and judge this learner sentence"
// — so they get different prompts. The judge needs only the target and the repeat (no history: it
// compares the repeat to the target, not to the conversation); the turn needs the prior history and
// the transcript as the current user message. The messages are wire-agnostic: each adapter maps
// them onto its own envelope.
func BuildMessages(pair Pair, scenarioTmpl string, req session.LLMRequest) []Message {
	if req.Target != "" {
		return []Message{
			{Role: "system", Content: judgePromptFor(pair)},
			{Role: "user", Content: "Target sentence: " + req.Target + "\nThe learner's repeat: " + req.Transcript},
		}
	}
	system := scenarioPrompt(pair, req.Difficulty, req.RejectedTarget)
	if scenarioTmpl != "" {
		system = RenderScenario(scenarioTmpl, pair, req.Difficulty, req.RejectedTarget)
	}
	system += recallNote(pair, req.Recall) + focusNote(pair, req.Focus)
	messages := []Message{{Role: "system", Content: system}}
	for _, m := range req.History {
		messages = append(messages, Message{Role: m.Role, Content: m.Content})
	}
	messages = append(messages, Message{Role: "user", Content: req.Transcript})
	return messages
}
