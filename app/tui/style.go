package tui

import "github.com/mrsimpson/talk-to-learn/app/session"

// WHY: raw SGR codes — the terminal already receives ANSI from the program (the cursor control),
// basic colors are universally supported, and a provisional UI earns no styling dependency. The
// view wraps first and styles after: escape bytes must never enter the width count. One color per
// layer, so the eye finds a layer instantly — the learner's words cyan, the guidance plain, the
// practice sentence (the focus of the turn) bold green, the machine's own lines dim, the
// difficulty yellow, drops dim yellow, failures red, the input line bold.
func styled(codes, line string) string {
	if line == "" {
		return line
	}
	return "\x1b[" + codes + "m" + line + "\x1b[0m"
}

const (
	styleTranscript = "36"
	stylePractice   = "1;32"
	styleQuiet      = "2"
	styleDifficulty = "33"
	styleDropped    = "2;33"
	styleFailure    = "31"
	styleInput      = "1"
)

func styleEvent(e session.Event, line string) string {
	switch e.Kind {
	case session.KindTranscript:
		return styled(styleTranscript, line)
	case session.KindTutorText:
		if e.Practice {
			return styled(stylePractice, line)
		}
		return line
	case session.KindDifficulty:
		return styled(styleDifficulty, line)
	case session.KindState:
		return styled(styleQuiet, line)
	case session.KindDropped:
		return styled(styleDropped, line)
	case session.KindFailure:
		return styled(styleFailure, line)
	default:
		return styled(styleQuiet, line)
	}
}
