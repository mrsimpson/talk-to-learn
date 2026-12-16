package conversation

import "github.com/mrsimpson/talk-to-learn/app/conversation/api"

// Step is the conversation machine: from a state and an input it returns the new state and the
// effects the conductor has to execute. It is pure: same state and input, same result; the input
// state is not modified.
//
// A transcript in the listening mode requests the LLM and waits for the answer.
// Every other combination of mode and input kind is not handled yet: the state stays as it is
// and there are no effects, so an input the machine does not know never corrupts the state.
func Step(s api.State, in api.Input) (api.State, []api.Effect) {
	if s.Mode == api.ModeListening && in.Kind == api.KindTranscript {
		return api.State{Mode: api.ModeAwaitingLLM}, []api.Effect{
			{Kind: api.EffectRequestLLM, Transcript: in.Text},
		}
	}
	return s, nil
}
