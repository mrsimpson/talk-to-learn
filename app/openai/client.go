package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

type Config struct {
	BaseURL string
	Model   string
	APIKey  string
	// WHY: the S2-lite probes showed reasoning volume dominates the turn's latency; the effort
	// knob is passed through verbatim and left empty to defer to the server's default.
	ReasoningEffort string
	// WHY: the language pair is locked in as configuration (Key Decisions, 2026-12-18): the
	// prompts anchor it — the model must know the learner's mother tongue (F1) and the target
	// language it teaches. The composition root supplies both.
	MotherTongue   string
	TargetLanguage string
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{}}
}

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
// scoped to the target-language practice sentences.
func scenarioPrompt(cfg Config) string {
	return "You are a strict " + cfg.TargetLanguage + " tutor conducting a spoken practice scenario. " +
		"The learner's mother tongue is " + cfg.MotherTongue + " and the language they are learning is " + cfg.TargetLanguage + ". " +
		"Utterances in " + cfg.MotherTongue + " are interactions, not practice: the learner may name the practice situation, ask about the language, or question the practice itself — answer them in the reply (verdict \"correct\", empty target) and keep the practice in " + cfg.TargetLanguage + ". " +
		"On the learner's first message, adopt the situation they name or establish a simple everyday " +
		"situation and state it in your reply; keep the scenario consistent across turns — every reply " +
		"advances it and gives the learner something to say next. " +
		"Earlier exchanges arrive as previous messages; the current sentence is the last user message. " +
		"Judge the " + cfg.TargetLanguage + " practice sentences strictly: any grammar, article, word-choice or meaning error " +
		`makes the verdict "wrong". Write the reply and, when the verdict is wrong, the corrected ` +
		"target in " + cfg.TargetLanguage + "; the target is the sentence the learner must repeat. " +
		"When the verdict is wrong, do not ask a new question in the reply — the learner must repeat " +
		"the target, so the reply only explains the error. " +
		"Respond with exactly one compact single-line JSON object and nothing else — no prose, no code " +
		"fences, no second object, no examples: " +
		`{"verdict": "correct" or "wrong", "target": "the sentence the learner must repeat, empty when ` +
		`correct", "reply": "your short ` + cfg.TargetLanguage + ` message"} — keys in that order, the reply last. ` +
		`Inside the JSON strings, escape every ASCII double quote as \" and never use typographic ` +
		`quotes like „ “ ” ‚ ‘ ’ « » — single quotes ' are fine. Keep the reply short.`
}

// WHY: the correction loop's near-miss judge. Where the scenario prompt judges a learner's first
// utterance strictly to surface errors, this prompt judges a REPEAT leniently: the learner is
// retrying a target they were just given, so natural variation — word order, politeness fillers,
// punctuation — is acceptable and only a real grammar, article, word-choice or meaning error is
// wrong. It returns the verdict and the tutor's reaction in one object, because the reaction IS the
// continuation and a near miss must cost a single call. Like the scenario prompt it names the
// configured target language and is tutor-specific; M9's language pack will carry it as data. The
// interaction rule (user refinement, live run 4): a mother-tongue utterance that is not a repeat
// attempt — a question about the language or the practice, a request for another situation — is
// judged an interaction (verdict correct, answered in the reply), so the machine's existing
// judging+correct path speaks the answer and returns to listening instead of trapping the learner
// in a target re-spoken.
func judgePromptFor(cfg Config) string {
	return "You are a " + cfg.TargetLanguage + " tutor in a correction loop, judging a learner's REPEATED sentence. " +
		"You are given the target sentence the learner was asked to repeat and the learner's actual repeat. " +
		"Judge whether the repeat is an acceptable, correct rendering of the target. Allow natural variation: " +
		"word order, politeness fillers such as bitte or gern, and punctuation differences are all acceptable. " +
		`Mark the verdict "wrong" only for a real grammar, article, word-choice or meaning error. ` +
		"The learner's mother tongue is " + cfg.MotherTongue + ": if the utterance is not a repeat attempt — a question or comment in " + cfg.MotherTongue + " about the language, the practice, or a request for another situation — it is an interaction, not an error, so mark the verdict \"correct\" and answer it in the reply, redirecting the practice if the learner asks. " +
		"Respond with exactly one compact single-line JSON object and nothing else — no prose, no code fences: " +
		`{"verdict": "correct" or "wrong", "reply": "a short ` + cfg.TargetLanguage + ` message that continues the practice or answers the learner when the verdict is correct; an empty string when wrong"} — ` +
		"keys in that order. Inside the JSON strings, escape every ASCII double quote as \\\" and never use " +
		"typographic quotes. Keep the reply short."
}

// WHY: a verdict reply is a few hundred bytes of JSON; a body beyond this cap is a runaway or
// hostile payload, and a guessed answer from a half-read body is worse than a visible failure.
const maxResponseBody = 512 * 1024

// WHY: the conductor echoes err.Error() into the TUI, so a non-200 body shrinks to this
// excerpt beside the status line — big enough to diagnose, small enough never to flood.
const maxErrorBodyExcerpt = 1024

// WHY: the judge request and the scenario turn ask different questions of the model — "is this
// repeat an acceptable rendering of the target?" versus "react to and judge this learner sentence"
// — so they get different prompts. The judge needs only the target and the repeat (no history: it
// compares the repeat to the target, not to the conversation); the turn needs the prior history and
// the transcript as the current user message.
func (c *Client) buildMessages(req session.LLMRequest) []chatMessage {
	if req.Target != "" {
		return []chatMessage{
			{Role: "system", Content: judgePromptFor(c.cfg)},
			{Role: "user", Content: "Target sentence: " + req.Target + "\nThe learner's repeat: " + req.Transcript},
		}
	}
	messages := []chatMessage{{Role: "system", Content: scenarioPrompt(c.cfg)}}
	for _, m := range req.History {
		messages = append(messages, chatMessage{Role: m.Role, Content: m.Content})
	}
	messages = append(messages, chatMessage{Role: "user", Content: req.Transcript})
	return messages
}

func (c *Client) Complete(ctx context.Context, req session.LLMRequest) (session.LLMAnswer, error) {
	messages := c.buildMessages(req)
	body, err := json.Marshal(chatRequest{
		Model:           c.cfg.Model,
		Messages:        messages,
		Temperature:     0,
		ReasoningEffort: c.cfg.ReasoningEffort,
		ResponseFormat:  verdictFormat,
	})
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: encode request: %w", err)
	}

	endpoint := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		// WHY: %w keeps errors.Is(err, context.Canceled/DeadlineExceeded) true through the
		// url.Error wrapper — the session checks ctx.Err() right after a Complete error.
		return session.LLMAnswer{}, fmt.Errorf("openai: send request: %w", err)
	}
	defer resp.Body.Close()

	// WHY: the conductor publishes err.Error() verbatim into a failure event, so the message
	// must name the failure — including the HTTP status — while a huge proxy error page must
	// never reach the screen: only a bounded excerpt of the body survives.
	if resp.StatusCode != http.StatusOK {
		return session.LLMAnswer{}, fmt.Errorf("openai: chat completions returned status %d: %s",
			resp.StatusCode, c.errorBodyExcerpt(resp.Body))
	}

	// WHY: reading one byte past the cap tells "exactly at the cap" apart from "over" without
	// draining a runaway body; a body past the cap is a half-read JSON and must fail visibly.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody+1))
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: read response: %w", err)
	}
	if len(raw) > maxResponseBody {
		return session.LLMAnswer{}, fmt.Errorf("openai: response body exceeds %d bytes", maxResponseBody)
	}

	var chat chatResponse
	if err := json.Unmarshal(raw, &chat); err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: decode response: %w", err)
	}
	if len(chat.Choices) == 0 {
		return session.LLMAnswer{}, errors.New("openai: response carries no choices")
	}

	content := strings.TrimSpace(chat.Choices[0].Message.Content)
	if content == "" {
		return session.LLMAnswer{}, errors.New("openai: the model returned empty content")
	}
	answer, ok := extractAnswer(content)
	if !ok {
		return session.LLMAnswer{}, errors.New("openai: the model returned no structured verdict JSON")
	}
	return answer, nil
}

// WHY: the excerpt is best-effort — a body that dies mid-read still leaves whatever arrived,
// which diagnoses better than an error about the error body. It is also the only path the
// untrusted body takes onto the screen, so it sanitizes there in an order that defeats each
// leak: redact before the cut, so a key straddling the cut leaves no matchable fragment; cut
// after redaction, so marker expansion cannot break the cap; filter last, so no control rune
// or mangled byte reaches the terminal.
func (c *Client) errorBodyExcerpt(body io.Reader) string {
	// WHY: the window must hold a straddling key whole — such a key can end at most at the cap
	// plus the key length — plus the one-byte-past probe as before; an empty key keeps the
	// original window shape.
	readCap := int64(maxErrorBodyExcerpt + 1)
	if c.cfg.APIKey != "" {
		readCap += int64(len(c.cfg.APIKey))
	}
	raw, _ := io.ReadAll(io.LimitReader(body, readCap))
	text := string(raw)
	// WHY: redact before the cut — after truncation a straddling key exists only as a prefix,
	// and ReplaceAll cannot match a fragment, so its first bytes would reach the TUI. Redact
	// before the control filter too, so a key carrying control characters is still matchable in
	// the raw text; an empty key would make ReplaceAll insert the marker between every rune, so
	// it skips redaction entirely.
	if c.cfg.APIKey != "" {
		text = strings.ReplaceAll(text, c.cfg.APIKey, "[redacted]")
		// WHY: an unmatched key occurrence always runs to the buffer's end — the bytes after it
		// were never read — so when the read FILLED the window, a straddling key can sit at the
		// text's tail as a proper prefix. Redacting an earlier whole copy shrinks the text and
		// drags that fragment below the cut, where it would survive: strip the longest trailing
		// proper prefix of the key first. A key shorter than two bytes has no proper prefix, and
		// a body that ended inside the window leaves the text untouched.
		if len(raw) == int(readCap) {
			for k := len(c.cfg.APIKey) - 1; k >= 1; k-- {
				if strings.HasSuffix(text, c.cfg.APIKey[:k]) {
					text = text[:len(text)-k]
					break
				}
			}
		}
	}
	// WHY: redaction can expand the buffer — a short key turns every occurrence into the
	// ten-byte marker — so the cut below restores the cap after it: the excerpt never exceeds
	// the cap plus the ellipsis, whatever the key length.
	// WHY: a read that filled the window means the body continued past the excerpt, so the
	// ellipsis marks a truncated excerpt even when redaction or the window-edge strip pulled the
	// text back under the cap — the marker must not vanish into the stripped case. A body of
	// exactly readCap bytes is indistinguishable from a longer one; the marker errs toward
	// "more follows", the safe side (D6 judge: the one-byte-wide case is cosmetic).
	truncated := len(text) > maxErrorBodyExcerpt || len(raw) == int(readCap)
	cut := len(text)
	if len(text) > maxErrorBodyExcerpt {
		// WHY: the cut is a byte cut, so a rune straddling the cap would split into a dangling
		// lead byte — back off to the last rune boundary, judged on the first dropped byte:
		// a continuation there means the cut landed mid-rune and the whole rune goes.
		cut = maxErrorBodyExcerpt
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
	}
	text = text[:cut]
	// WHY: the whole control set must not drive the terminal — not only the runes below 0x20,
	// but DEL, the C1 range (the 8-bit CSI, …) and invalid bytes, which are no rune at all;
	// replacing them 1:1 with a space keeps the text length stable and the words apart, so the
	// excerpt stays diagnosable.
	// WHY: invalid bytes map to a space, never to U+FFFD — the replacement rune would put the
	// sanitizer's own mangling on the screen. A server-sent literal U+FFFD decodes with width 3
	// and stays: only width-1 RuneErrors are invalid bytes.
	var out strings.Builder
	out.Grow(len(text))
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			out.WriteByte(' ')
		case unicode.IsControl(r):
			out.WriteByte(' ')
		default:
			out.WriteRune(r)
		}
		i += size
	}
	text = out.String()
	if truncated {
		return strings.TrimSpace(text) + "…"
	}
	return strings.TrimSpace(text)
}

// WHY: the verdict key must be present — an object without it is not an answer, and the adapter
// never guesses one. The values themselves pass through untouched; judging them is the machine's job.
type rawAnswer struct {
	Verdict *string `json:"verdict"`
	Target  string  `json:"target"`
	Reply   string  `json:"reply"`
}

// WHY: real models wrap the answer in code fences or prose, so the adapter scans for the first
// balanced object that decodes to an answer instead of trusting the payload to be pure JSON.
// The lenient field scan runs only when this yields nothing — a well-formed payload must never
// be rewritten by a looser reading.
func extractAnswer(content string) (session.LLMAnswer, bool) {
	if answer, ok := extractAnswerStrict(content); ok {
		return answer, true
	}
	return extractAnswerLenient(content)
}

// WHY: a verdict JSON is a few hundred bytes and a realistic prose prefix is short, so the
// strict scan reads only this window — a generous margin over the 16 KiB the parser pins
// demand, and the bound that keeps a pathological body of unmatched braces from making the
// scan quadratic in the full content. Content beyond the window is not strictly scanned: the
// window bounds the strict path's work, and a verdict arbitrarily far in fails visibly or
// recovers through the lenient scan (linear regexp passes).
const maxStrictScanWindow = 64 * 1024

// WHY: every examined candidate costs at most a window scan, so the candidate count is
// bounded too — a body of nothing but unmatched braces or declined objects stops the strict
// scan after this many attempts instead of once per brace. Worst-case work stays at
// window × candidates (a few MiB), which keeps the strict path in milliseconds.
const maxStrictCandidates = 64

func extractAnswerStrict(content string) (session.LLMAnswer, bool) {
	window := content
	if len(window) > maxStrictScanWindow {
		window = window[:maxStrictScanWindow]
	}
	candidates := 0
	for i := 0; i < len(window); {
		if candidates >= maxStrictCandidates {
			return session.LLMAnswer{}, false
		}
		candidates++
		offset := strings.IndexByte(window[i:], '{')
		if offset < 0 {
			return session.LLMAnswer{}, false
		}
		i += offset
		end, ok := balancedObject(window, i)
		if !ok {
			// WHY: a chatty model can leak an unterminated brace before the real JSON; that
			// brace can never close, so skip it and keep scanning for a later, balanced one.
			i++
			continue
		}
		var raw rawAnswer
		if err := json.Unmarshal([]byte(content[i:end+1]), &raw); err == nil && raw.Verdict != nil {
			// WHY: an unescaped quote inside a string throws the quote tracking off, and the
			// object then ends early while the reply lives on — a trailing continuation is that
			// leftover, and the lenient whole-content scan owns it. Trailing content carrying a
			// new object is no continuation: the first decodable answer must not be flipped.
			// WHY: the trailing check reads the full content, not just the window — a second
			// object behind the window edge must still decline the continuation reading.
			if !looksLikeReplyContinuation(content[end+1:]) {
				return session.LLMAnswer{Verdict: *raw.Verdict, Target: raw.Target, Reply: raw.Reply}, true
			}
		}
		i++
	}
	return session.LLMAnswer{}, false
}

// WHY: the trailing text is the reply's continuation only when it ends the way the reply's own
// string would — an unescaped quote closing into a brace — and carries no second object: a
// trailing "{...}" is a different answer whose reading must not silently flip the first
// decodable object's verdict. A trailing text that merely carries the word "verdict" has no
// braces and is no second object, so it stays a continuation and the lenient scan recovers the
// full reply.
func looksLikeReplyContinuation(trailing string) bool {
	if strings.Contains(trailing, "{") {
		return false
	}
	for i := 0; i < len(trailing); i++ {
		switch trailing[i] {
		case '\\':
			i++ // WHY: the escaped character is neither a quote nor a brace, so it never counts
		case '"':
			if strings.HasPrefix(strings.TrimLeft(trailing[i+1:], " \t\n\r"), "}") {
				return true
			}
		}
	}
	return false
}

// WHY: braces and quotes inside JSON strings must not count toward the depth — a naive count
// would end the object early inside a string like "er sagt {hallo}".
func balancedObject(s string, start int) (int, bool) {
	depth, inString, escaped := 0, false, false
	for i := start; i < len(s); i++ {
		switch c := s[i]; {
		case escaped:
			escaped = false
		case c == '\\' && inString:
			escaped = true
		case c == '"':
			inString = !inString
		case inString:
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

// WHY: the schema is fixed at three keys, so malformed-but-recoverable content still has one
// reading — but the verdict comes only from this pattern: a payload without "verdict": "correct"
// or "wrong" is no answer, and leniency must never guess one.
var verdictPattern = regexp.MustCompile(`"verdict"\s*:\s*"(correct|wrong)"`)

func extractAnswerLenient(content string) (session.LLMAnswer, bool) {
	match := verdictPattern.FindStringSubmatch(content)
	if match == nil {
		return session.LLMAnswer{}, false
	}
	reply, ok := lenientReply(content)
	if !ok {
		return session.LLMAnswer{}, false
	}
	return session.LLMAnswer{Verdict: match[1], Target: lenientTarget(content), Reply: reply}, true
}

// WHY: the target ends where the reply key begins — the whitespace-tolerant quote-comma-quote
// sequence before "reply" — because stray quotes inside the target must not end it and a compact
// or spaced payload has exactly one reading. Without a reply key, the target's own closing quote
// ends it at the object end.
var targetReplyBoundary = regexp.MustCompile(`"\s*,\s*"reply"`)

func lenientTarget(content string) string {
	key := strings.Index(content, `"target"`)
	if key < 0 {
		return ""
	}
	value := content[key+len(`"target"`):]
	open := strings.IndexByte(value, '"')
	if open < 0 {
		return ""
	}
	value = value[open+1:]
	if boundary := targetReplyBoundary.FindStringIndex(value); boundary != nil {
		return value[:boundary[0]]
	}
	if strings.Contains(content, `"reply"`) {
		return ""
	}
	endQuote := strings.LastIndexByte(value, '"')
	if endQuote < 0 {
		return ""
	}
	return value[:endQuote]
}

// WHY: the reply is the object's last string, so it runs to the LAST whitespace-tolerant
// quote-brace of the content — the first one would cut it short at a stray quote inside the
// reply. A reply key whose string never closes is a truncation, not an answer: the session must
// fall back on a visible failure instead of a half-recovered success.
var replyClosePattern = regexp.MustCompile(`"\s*}`)

func lenientReply(content string) (string, bool) {
	key := strings.Index(content, `"reply"`)
	if key < 0 {
		return "", true
	}
	value := content[key+len(`"reply"`):]
	open := strings.IndexByte(value, '"')
	if open < 0 {
		return "", false
	}
	value = value[open+1:]
	closes := replyClosePattern.FindAllStringIndex(value, -1)
	if len(closes) == 0 {
		return "", false
	}
	return value[:closes[len(closes)-1][0]], true
}
