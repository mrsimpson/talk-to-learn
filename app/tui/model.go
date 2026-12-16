package tui

import (
	"strings"

	"charm.land/bubbletea/v2"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

var _ tea.Model = (*Model)(nil)

// WHY: program.Send carries the conductor's events from the conductor's goroutine into the single
// UI goroutine — Shell.Publish is an unlocked append, so the wiring marshals every event through
// Update instead of calling Publish across goroutines.
type EventMsg struct {
	Event session.Event
}

// WHY: the model is the wiring's adapter around the shell core — it owns the key policy (what a
// terminal key means given the line's state) and routes the program's messages to the *Shell; it
// mutates the shell in place, so Update always returns the same model and C1 starts no tea.Cmd.
type Model struct {
	shell *Shell
	width int
}

func NewModel(shell *Shell) *Model {
	return &Model{shell: shell, width: shell.Width()}
}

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
	}
	return m, nil
}

// WHY: the wrapping lives at the tea boundary — Shell.View stays the semantic one-line-per-event
// stream, and the view wraps every line at the window width: the width the shell was constructed
// with until the first WindowSizeMsg sets a new one; width <= 0 disables wrapping.
func (m *Model) View() tea.View {
	lines := m.shell.View()
	wrapped := make([]string, 0, len(lines))
	for _, line := range lines {
		wrapped = append(wrapped, wrapLine(line, m.width)...)
	}
	return tea.View{Content: strings.Join(wrapped, "\n")}
}

// WHY: the wrap counts RUNES — the screen counts columns, not bytes, and German umlauts make the
// two differ by one per umlaut. Greedy: a line ends at the last space that fits, and a space at
// exactly the width still fits — the scan's bound is the width itself — and the break consumes
// that one space, so space-broken lines rejoin with one space each to the original. A word with
// no space to break at is hard-broken at exactly the width and rejoins with no separator, since
// the hard break sits inside the word; a line at or under the width stays verbatim, double
// spaces included.
func wrapLine(line string, width int) []string {
	if width <= 0 {
		return []string{line}
	}
	runes := []rune(line)
	if len(runes) <= width {
		return []string{line}
	}

	var lines []string
	for len(runes) > width {
		// WHY: the scan may reach index width because the loop guard holds — len(runes) > width
		// at every iteration — so the bound is in range and a space sitting exactly there is
		// considered; the break below consumes it like any other break space.
		lastSpace := -1
		for i := width; i >= 0; i-- {
			if runes[i] == ' ' {
				lastSpace = i
				break
			}
		}
		if lastSpace > 0 {
			lines = append(lines, string(runes[:lastSpace]))
			runes = runes[lastSpace+1:]
			continue
		}
		// WHY: no space to break at within the width (or none but the first rune): the word
		// continues on the next line, hard-broken at exactly the width.
		lines = append(lines, string(runes[:width]))
		runes = runes[width:]
	}
	return append(lines, string(runes))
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
	default:
		m.shell.Type(key.Text)
	}
}
