# Fixtures

## brot.wav

The sentence "Ich möchte ein Brot kaufen." — 1.86 s, 16 kHz mono PCM16,
59 KB. Generated 2026-12-16 with the macOS system voice:

    say -v Anna -o brot.aiff "Ich möchte ein Brot kaufen."
    ffmpeg -y -i brot.aiff -ar 16000 -ac 1 -c:a pcm_s16le brot.wav

Shared speech fixture for the STT and VAD contract tests (design.md: test
vectors are language-neutral files in testdata, shared by all
implementations of a port).

Provenance note (M3.1b judge, P3): the audio is the output of an Apple
system voice; its redistribution terms were not verified. The repository
has no push remote yet — regenerate the file with a permissively licensed
TTS (e.g. a Piper de_DE voice) before the first push if those terms
matter.
