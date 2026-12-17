module s1

go 1.27

// WHY: the harness transcribes with the same pinned whisper.cpp the app links — the bindings are
// not a released module, so the replace points the import at the checkout the build produces.
// The kit is its own module so the main module's build, tests and the architecture test never
// see it (spikes are probes, not system scope).
require github.com/ggerganov/whisper.cpp/bindings/go v0.0.0-00010101000000-000000000000

replace github.com/ggerganov/whisper.cpp/bindings/go => ../../third_party/whisper.cpp/bindings/go
