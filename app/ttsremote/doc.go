// WHY: bb-tts-remote — the remote speech synthesis adapters, one package with one file per
// provider. Each implements the same if-tts port the local engine does, so the voice picks a
// speaker without knowing which provider answers. Remote, on explicit opt-in.
package ttsremote
