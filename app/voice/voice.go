// The contract of if-voice is defined here: commands to the voice, as typed messages. The voice is
// output only at this port: what the learner says arrives through the session's input source
// (session.InputSource), merged with the UI commands. The types come with the voice milestones;
// this file names the port.
package voice

import "context"

// SpeakCommand asks the voice to say Text to the learner, verbatim. Cleaning the text for speech
// is the voice's business, not the caller's.
type SpeakCommand struct {
	Text string
}

// Voice is the port to the voice pipeline. Every blocking call takes a context.
type Voice interface {
	// Speak blocks until the text has been spoken or ctx is done.
	Speak(ctx context.Context, cmd SpeakCommand) error
}
