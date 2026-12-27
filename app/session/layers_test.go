package session

import (
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/conversation"
	"github.com/mrsimpson/talk-to-learn/app/session/speech"
)

// WHY: the conversation and the speech contract each name the layers, because neither may import
// the other, and the session converts one into the other. A renamed layer would otherwise be
// spoken in a mode that should drop it.
func TestTheLayersOfTheConversationAreTheLayersOfTheSpeech(t *testing.T) {
	for from, to := range map[conversation.SpeakContent]speech.Content{
		conversation.SpeakFeedback: speech.ContentFeedback,
		conversation.SpeakScenario: speech.ContentScenario,
		conversation.SpeakPartner:  speech.ContentPartner,
		conversation.SpeakPractice: speech.ContentPractice,
	} {
		if speech.Content(from) != to {
			t.Errorf("layer %q of the conversation is %q in the speech contract", from, to)
		}
	}
}
