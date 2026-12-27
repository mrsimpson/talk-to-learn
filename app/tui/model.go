package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

var _ tea.Model = (*Model)(nil)

// WHY: the engine/config summary the wiring hands the view — which LLM and speech engines the run
// uses. The conductor never sees this (it is composition-root state, not conversation state), so it
// is injected at the tea boundary, not carried on the event stream. Plain data: the view formats it
// and owns no behaviour. The mic is not here — the shell owns that runtime state.
type Config struct {
	// WHY: the user-facing provider names (omlx, anthropic, elevenlabs, local), never the keys:
	// the panel shows the learner whether the conversation and the voice are local or remote.
	LLMProvider string
	TTSProvider string

	LLMBase   string
	LLMModel  string
	LLMEffort string

	STTModel string
	VADModel string

	// WHY: language code → voice name; empty keeps the tutor silent (text-first). The panel lists
	// them sorted by code.
	TTSVoices map[string]string

	MotherTongue   string
	TargetLanguage string

	// WHY: the name of the learner's own prompt file, because it decides how the tutor behaves;
	// empty is the built-in prompt.
	PromptFile string
}

// WHY: program.Send carries the conductor's events from the conductor's goroutine into the single
// UI goroutine — Shell.Publish is an unlocked append, so the wiring marshals every event through
// Update instead of calling Publish across goroutines.
type EventMsg struct {
	Event session.Event
}

// WHY: the model is the wiring's adapter around the shell core — it owns the key policy (what a
// terminal key means given the line's state) and routes the program's messages to the *Shell; it
// mutates the shell in place, so Update always returns the same model and C1 starts no tea.Cmd.
// Beside the shell it keeps the view's own state: the engine config to show, the transcript scroll,
// the help overlay and the narrow-mode panel toggle, plus the transcript layout cache.
type Model struct {
	shell  *Shell
	cfg    Config
	width  int
	height int

	// WHY: the transcript scroll is the count of lines held above the viewport; 0 follows the
	// newest line. Scrolling up anchors the view while new lines arrive below (the transcript()
	// adjustment), so reading history is not yanked away mid-sentence.
	scroll int
	// WHY: the help overlay and the narrow-mode panel toggle are pure view state — no session
	// command, no wiring; 'any key closes' the overlay and 'tab' swaps the pane on small screens.
	help  bool
	panel bool

	// WHY: the transcript layout cache — the laid-out lines, the event count and the width they
	// were laid out at. A new event or a resize relayouts; otherwise the scroll window is sliced
	// from the cache, so the per-frame cost is a slice, not a re-wrap of the whole conversation.
	lines    []string
	linesRev int
	linesW   int
	// WHY: which sentence shows its parts, by its place in the event stream. They are a help the
	// learner asks for, so every new sentence starts without them.
	partsOpen map[int]bool
	// WHY: the list of expressions stands in the transcript's place and scrolls from its top; the
	// transcript keeps its own place for when the learner comes back.
	list       bool
	listScroll int
	// WHY: the last rendered body height, so pgup/pgdn move by a real page even before the first
	// paint has set it.
	lastBodyH int
}

func NewModel(shell *Shell) *Model {
	return &Model{shell: shell, width: shell.Width(), partsOpen: map[int]bool{}}
}

// WHY: the wiring injects the engine config once, before the first paint — the view reads it every
// frame, but nothing about it changes mid-run.
func (m *Model) SetConfig(cfg Config) { m.cfg = cfg }

func (m *Model) Init() tea.Cmd {
	return nil
}

// WHY: only events, key presses and resizes are routed; everything else the program delivers —
// key releases, mouse, focus — is ignored, and no message kicks off asynchronous work.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case EventMsg:
		m.shell.Publish(msg.Event)
	case tea.KeyPressMsg:
		m.press(tea.Key(msg))
	case tea.WindowSizeMsg:
		m.shell.Resize(msg.Width)
		m.width = msg.Width
		m.height = msg.Height
	}
	return m, nil
}

// WHY: the layout lives at the tea boundary — the shell keeps the event stream, the view renders a
// full screen: a header (the machine's state), a body (the transcript beside the panel when wide,
// one or the other when narrow), the input line and a footer of key hints. The help overlay is
// composited over the screen when open. Alt screen, like agentic-office: this is an application,
// not a scrollback.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "talk-to-learn"
	return v
}

// WHY: the screen is built top to bottom and every row is fitted to the width, so the layout never
// overflows the terminal. The help overlay composites over the finished screen, centered.
func (m *Model) render() string {
	w, h := m.width, m.height
	if w < 1 || h < 1 {
		return ""
	}
	input := m.inputLines(w)
	bodyH := h - 1 - len(input) - 1
	if bodyH < 1 {
		bodyH = 1
	}
	m.lastBodyH = bodyH

	var body []string
	switch {
	case m.wide():
		pw := panelWidth(w)
		// WHY: one column of air between the two frames reads cleaner than two borders touching.
		leftW := w - pw - 1
		title, foot := "transcript", ""
		var tl []string
		if m.list {
			title, foot = "expressions", "# returns"
			tl = m.expressionLines(leftW-4, bodyH-2)
		} else {
			lines, above := m.transcript(leftW-4, bodyH-2)
			tl = lines
			if above {
				foot = "↑ history · end returns"
			}
		}
		left := strings.Split(box(title, foot, tl, leftW, bodyH), "\n")
		right := strings.Split(box("session", "", m.panelLines(pw-4, bodyH-2), pw, bodyH), "\n")
		for i := 0; i < bodyH; i++ {
			l, r := "", ""
			if i < len(left) {
				l = left[i]
			}
			if i < len(right) {
				r = right[i]
			}
			body = append(body, l+" "+r)
		}
	case m.panel:
		body = m.panelLines(w-2, bodyH)
		for i := range body {
			body[i] = " " + fit(body[i], w-2)
		}
	case m.list:
		body = m.expressionLines(w-2, bodyH)
		for i := range body {
			body[i] = " " + fit(body[i], w-2)
		}
	default:
		tl, _ := m.transcript(w-2, bodyH)
		body = tl
		for i := range body {
			body[i] = " " + fit(body[i], w-2)
		}
	}

	rows := []string{m.header(w)}
	rows = append(rows, body...)
	rows = append(rows, input...)
	rows = append(rows, m.footer(w))
	for i := range rows {
		rows[i] = fit(rows[i], w)
	}
	screen := strings.Join(rows, "\n")

	if !m.help {
		return screen
	}
	over := m.helpBox()
	ow, oh := lipgloss.Size(over)
	x, y := max(0, (w-ow)/2), max(0, (h-oh)/2)
	return lipgloss.NewCompositor(lipgloss.NewLayer(screen), lipgloss.NewLayer(over).X(x).Y(y).Z(1)).Render()
}

// WHY: the two-pane layout needs room for a side panel beside the transcript; below it the view is
// a single pane and 'tab' swaps it. The thresholds are agentic-office's, tuned for a readable
// transcript rather than a cramped one.
func (m *Model) wide() bool { return m.width >= wideMinWidth && m.height >= wideMinHeight }

func panelWidth(w int) int { return min(max(w/3, 32), 46) }

const (
	wideMinWidth  = 96
	wideMinHeight = 14
)

// WHY: the header is the machine's state at a glance — the title on the left, the capability target,
// the current mode and the mic on the right. It degrades by dropping the least important parts
// until the line fits, so a narrow terminal still shows the mic.
func (m *Model) header(w int) string {
	title := stTitle.Render("▞▚ talk-to-learn")
	var right []string
	if diff := m.latestDifficulty(); diff != nil {
		right = append(right, stDifficulty.Render(fmt.Sprintf("[%s · %d words · %d known]",
			diff.Level, diff.MaxSentenceWords, diff.KnownWords)))
	}
	if mode := m.latestMode(); mode != "" {
		right = append(right, stFaint.Render("● "+mode))
	}
	if tag := m.voiceTag(); tag != "" {
		right = append(right, tag)
	}
	right = append(right, m.micTag())
	return spread(title, strings.Join(right, "  "), w)
}

// WHY: the voice mode chip — how much of the conversation the tutor speaks aloud, the state the
// learner toggles with 'v'. The color encodes the loudness: silent sits quiet in the border
// color, conversation lights up, hands-off burns green. It stands in only when the run has
// voices to speak with — a keyboard-only run has no mode to show.
func (m *Model) voiceTag() string {
	if !m.shell.HasVoiceModes() {
		return ""
	}
	switch m.shell.VoiceMode() {
	case "hands-off":
		return micChip("♪ hands-off", cGreen, "#000000")
	case "conversation":
		return micChip("♪ conversation", cAccent, "#000000")
	default:
		return micChip("♪ silent", cBorder, "#000000")
	}
}

// WHY: the newest state event is the current mode; the transcript no longer carries it, so the
// header is where the learner watches the machine step.
func (m *Model) latestMode() string {
	events := m.shell.Events()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == session.KindState {
			return events[i].Mode
		}
	}
	return ""
}

// WHY: the mic is the one state the learner must never miss — a colored chip, ON AIR while the tutor
// listens, MUTED while 'm' holds it, NO MIC when the run has no microphone to mute.
func (m *Model) micTag() string {
	switch {
	case !m.shell.HasMic():
		return micChip("NO MIC", cBorder, "#000000")
	case m.shell.Muted():
		return micChip("MUTED", cYellow, "#000000")
	default:
		return micChip("ON AIR", cGreen, "#000000")
	}
}

// WHY: a pane is a frame with a title in its upper edge and an optional note in its lower edge —
// the note carries the scroll hint when the learner is reading history.
func box(title, foot string, lines []string, w, h int) string {
	iw := w - 4
	top := "╭─ " + title + " "
	topStr := stBorder.Render("╭─ ") + stLabel.Render(title) +
		stBorder.Render(" "+strings.Repeat("─", max(0, w-lipgloss.Width(top)-1))+"╮")
	bottomStr := stBorder.Render("╰" + strings.Repeat("─", max(0, w-2)) + "╯")
	if foot != "" && lipgloss.Width(foot)+6 <= w {
		bottomStr = stBorder.Render("╰"+strings.Repeat("─", max(0, w-lipgloss.Width(foot)-5))+" ") +
			stWarn.Render(foot) + stBorder.Render(" ─╯")
	}
	out := []string{topStr}
	for i := 0; i < h-2; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out = append(out, stBorder.Render("│")+" "+fit(l, iw)+" "+stBorder.Render("│"))
	}
	return strings.Join(append(out, bottomStr), "\n")
}

// WHY: the transcript window — the laid-out conversation sliced to the body height at the current
// scroll, plus whether newer lines wait below. The layout is cached by event count and width; while
// the learner reads history (scroll > 0) newly arrived lines push the scroll down so the view stays
// put instead of being yanked to the bottom mid-sentence.
func (m *Model) transcript(w, h int) ([]string, bool) {
	if w < 1 || h < 1 {
		return nil, false
	}
	rev := len(m.shell.Events())
	if m.linesRev != rev || m.linesW != w {
		before := len(m.lines)
		m.lines = m.layoutTranscript(w)
		m.linesRev, m.linesW = rev, w
		if m.scroll > 0 {
			m.scroll += len(m.lines) - before
		}
	}
	m.scroll = max(0, min(m.scroll, len(m.lines)-h))
	end := len(m.lines) - m.scroll
	out := append([]string(nil), m.lines[max(0, end-h):end]...)
	for len(out) < h {
		out = append(out, "")
	}
	return out, m.scroll > 0
}

// WHY: the conversation is the transcript, dropped lines and failures; the machine's status lives in
// the header and the panel, and the timings stay off the screen (the stream carries them, the view
// shows none). An empty conversation invites the first sentence.
func (m *Model) layoutTranscript(w int) []string {
	var out []string
	mode := ""
	for i, e := range m.shell.Events() {
		if e.Kind == session.KindState {
			mode = e.Mode
		}
		// WHY: the label names whose sentence follows; only the machine's mode tells a suggestion
		// from a sentence that must be repeated.
		if e.Practice {
			label := "you can say:"
			if mode == modeCorrecting {
				label = "please say this sentence:"
			}
			out = append(out, glossLines(label, max(w, 4)-2)...)
		}
		out = append(out, transcriptLines(e, w)...)
		if m.partsOpen[i] && e.Partner && e.Translation != "" {
			out = append(out, glossLines("("+e.Translation+")", max(w, 4)-2)...)
		}
		if m.partsOpen[i] {
			out = append(out, partLines(e.Parts, w)...)
		}
	}
	if len(out) == 0 {
		return []string{stFaint.Render("Speak, or type a sentence and press Enter.")}
	}
	return out
}

// WHY: the input line is where the learner writes; it wraps so a long sentence stays whole, and it
// is bold so the eye finds the cursor.
func (m *Model) inputLines(w int) []string {
	text := "> " + m.shell.Line()
	if w < 4 {
		w = 4
	}
	var out []string
	for _, l := range strings.Split(ansi.Wrap(text, w, ""), "\n") {
		out = append(out, stInput.Render(l))
	}
	return out
}

// WHY: the footer is the controls made discoverable — the key hints the learner does not yet know
// by heart, dimmed so they sit under the conversation, with 'tab' offered only where it does
// something (the narrow single pane).
func (m *Model) footer(w int) string {
	hint := func(k, label string) string { return stKey.Render(k) + " " + stFaint.Render(label) }
	hints := []string{
		hint("r", "repeat"), hint("l", "listen"), hint("s", "speak"),
		hint("+", "parts"), hint("#", "list"), hint("v", "voice"), hint("m", "mute"), hint("?", "keys"), hint("q", "quit"),
	}
	// WHY: 80 columns do not hold every hint; scrolling is the one a learner finds without help.
	if m.wide() {
		hints = append(hints, hint("↑↓", "scroll"))
	} else {
		hints = append(hints, hint("tab", "panel"))
	}
	return " " + strings.Join(hints, "  ")
}

// WHY: the keys overlay answers "what does this thing do" — every control, and the fact that any key
// closes it. The key column is wide enough for the longest label ("pgup/pgdn", "q, ctrl+c") so none
// is truncated, and the fit pads to it, so every label starts at the same column with a space.
func (m *Model) helpBox() string {
	row := func(key, label string) string { return fit(stKey.Render(key), 11) + label }
	return m.overlay("Keys", []string{
		row("Enter", "send your sentence"),
		row("r", "repeat the last practice sentence"),
		row("l", "hear your partner's last sentence again"),
		row("s", "hear the sentence you can say"),
		row("+", "show or hide the parts of your sentence and what your partner said"),
		row("#", "list all expressions you have met"),
		row("v", "cycle the voice mode: silent, conversation, hands-off"),
		row("m", "mute or unmute the microphone"),
		row("↑ ↓", "scroll the transcript"),
		row("pgup/pgdn", "scroll a page"),
		row("home/end", "jump to the top / bottom"),
		row("tab", "show the panel (narrow screens)"),
		row("q, ctrl+c", "quit"),
	}, stFaint.Render("any key closes"))
}

// WHY: the overlay is a centered rounded box — a title, the body lines and the closing hint.
func (m *Model) overlay(title string, body []string, keys string) string {
	w := min(m.width-2, 56)
	if w < 12 {
		return ""
	}
	lines := []string{stTitle.Render(title), ""}
	for _, b := range body {
		lines = append(lines, strings.Split(ansi.Wrap(b, w-6, ""), "\n")...)
	}
	if keys != "" {
		lines = append(lines, "", keys)
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).
		Padding(1, 2).Width(w).Render(strings.Join(lines, "\n"))
}

// WHY: fit cuts or pads a string to exactly w cells — ansi.Truncate counts display width, so umlauts
// and the box-drawing runes never overflow the frame.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	if n := w - lipgloss.Width(s); n > 0 {
		s += strings.Repeat(" ", n)
	}
	return s
}

// WHY: spread puts the title and the state at the two ends of a header line; the title is cut first
// when room is tight.
func spread(left, right string, w int) string {
	rw := lipgloss.Width(right)
	if rw >= w {
		return fit(right, w)
	}
	return fit(left, w-rw-1) + " " + right
}

// WHY: the key policy lives in the adapter, not the shell — Shell.KeyPress and HandleKey stay the
// plain command plumbing, while the model decides what each terminal key means.
func (m *Model) press(key tea.Key) {
	// WHY: ctrl+c is the terminal's interrupt key, not a binding — it always quits, whatever the
	// line holds, and sends nothing.
	if key.Code == 'c' && key.Mod.Contains(tea.ModCtrl) {
		m.shell.KeyPress(KeyCtrlC)
		return
	}
	// WHY: with the help overlay open, any key closes it and does nothing else — the overlay is a
	// moment, not a mode; ctrl+c still quit above.
	if m.help {
		m.help = false
		return
	}
	// WHY: the navigation keys are special keys (empty Text), so they route on the Code before the
	// text guard — scrolling and the panel toggle work even while a sentence is being typed.
	if m.list && m.scrollList(key.Code) {
		return
	}
	switch key.Code {
	case tea.KeyUp:
		m.scroll += 1
		return
	case tea.KeyDown:
		m.scroll -= 1
		return
	case tea.KeyPgUp:
		m.scroll += m.pageStep()
		return
	case tea.KeyPgDown:
		m.scroll -= m.pageStep()
		return
	case tea.KeyHome:
		// WHY: a scroll huge enough that the next paint clamps it to the top — the transcript
		// slices against the laid-out length, so "jump to top" needs no arithmetic of its own.
		m.scroll = 1 << 30
		return
	case tea.KeyEnd:
		m.scroll = 0
		return
	case tea.KeyTab:
		if !m.wide() {
			m.panel = !m.panel
		}
		return
	}
	if key.Code == tea.KeyBackspace {
		m.shell.Backspace()
		return
	}
	// WHY: Enter routes on the Code, not the Text — the terminal reports a bare Key{Code:
	// KeyEnter} — and before the empty-Text guard, or the submit key would never reach the
	// shell; an empty line is the shell's own no-op.
	if key.Code == tea.KeyEnter {
		m.shell.Submit()
		return
	}
	if key.Text == "" {
		return
	}
	// WHY: an empty line means "no text in progress", so the bound keys mean what the bindings
	// say; a non-empty line makes every printable key text, command runes included.
	if m.shell.Line() != "" {
		m.shell.Type(key.Text)
		return
	}
	switch key.Text {
	case "r":
		m.shell.KeyPress(KeyRepeatTarget)
	case "l":
		m.shell.KeyPress(KeyListenAgain)
	case "q":
		m.shell.KeyPress(KeyQuit)
	case "s":
		m.shell.KeyPress(KeySpeech)
	case "m":
		m.shell.KeyPress(KeyMute)
	case "v":
		m.shell.KeyPress(KeyVoiceMode)
	case string(KeyParts):
		m.toggleParts()
	case string(KeyExpressions):
		m.toggleList()
	case "?":
		m.help = true
	default:
		m.shell.Type(key.Text)
	}
}

func (m *Model) toggleList() {
	m.list, m.listScroll = !m.list, 0
	if !m.list {
		return
	}
	m.panel = false
	// WHY: the session sends the list by itself once it was sent or grew, so only the first look
	// has to ask.
	if m.expressions() == nil {
		_ = m.shell.KeyPress(KeyExpressions)
	}
}

func (m *Model) expressions() *session.Event {
	events := m.shell.Events()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == session.KindExpressions {
			return &events[i]
		}
	}
	return nil
}

func (m *Model) expressionLines(w, h int) []string {
	var lines []string
	switch e := m.expressions(); {
	case e == nil:
		lines = []string{stFaint.Render("loading …")}
	case len(e.Expressions) == 0:
		lines = []string{stFaint.Render("Nothing yet. The expressions of the sentences you can say appear here.")}
	default:
		lines = append(lines, stFaint.Render(fmt.Sprintf("%d expressions, newest first", len(e.Expressions))), "")
		for _, p := range e.Expressions {
			lines = append(lines, expressionLine(p, w))
		}
	}
	m.listScroll = max(0, min(m.listScroll, len(lines)-h))
	out := append([]string(nil), lines[m.listScroll:min(len(lines), m.listScroll+h)]...)
	for len(out) < h {
		out = append(out, "")
	}
	return out
}

func (m *Model) scrollList(code rune) bool {
	switch code {
	case tea.KeyUp:
		m.listScroll--
	case tea.KeyDown:
		m.listScroll++
	case tea.KeyPgUp:
		m.listScroll -= m.pageStep()
	case tea.KeyPgDown:
		m.listScroll += m.pageStep()
	case tea.KeyHome:
		m.listScroll = 0
	case tea.KeyEnd:
		m.listScroll = 1 << 30
	case tea.KeyEscape:
		m.list = false
	default:
		return false
	}
	return true
}

// WHY: help for the current turn: the newest sentence of the learner opens its parts, and the
// newest line of the partner its meaning. An older sentence never opens instead, because the
// learner is no longer at it. The layout cache does not see this change.
func (m *Model) toggleParts() {
	events := m.shell.Events()
	practice, partner := -1, -1
	for i := len(events) - 1; i >= 0 && events[i].Kind != session.KindTranscript; i-- {
		if practice < 0 && events[i].Practice {
			practice = i
		}
		if partner < 0 && events[i].Partner {
			partner = i
		}
	}
	open := !m.partsOpen[practice] && !m.partsOpen[partner]
	for _, i := range []int{practice, partner} {
		if i >= 0 {
			m.partsOpen[i] = open
		}
	}
	m.linesRev = -1
}

// WHY: a page is the current body height, so pgup/pgdn move by what is actually on screen; before
// the first paint it is zero and the page keys simply do nothing yet.
func (m *Model) pageStep() int {
	if m.lastBodyH < 1 {
		return 1
	}
	return m.lastBodyH
}
