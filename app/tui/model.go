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
}

func NewModel(shell *Shell) *Model {
	return &Model{shell: shell}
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
	}
	return m, nil
}

func (m *Model) View() tea.View {
	return tea.View{Content: strings.Join(m.shell.View(), "\n")}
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
