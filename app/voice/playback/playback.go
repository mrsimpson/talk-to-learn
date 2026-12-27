package playback

import "context"

// WHY: if-playback — audio becomes sound. Play blocks until the audio has finished or ctx is
// cancelled; a cancelled run stops the sound (the engine behind the port kills its process), so
// the caller never leaves audio playing after an error.
type Playback interface {
	Play(ctx context.Context, audio []byte) error
}
