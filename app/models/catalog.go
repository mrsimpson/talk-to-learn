package models

import "context"

// WHY: the checksum is the contract — a download with any other checksum is thrown away, so the
// app never loads a file it does not know.
type Model struct {
	Name      string
	File      string
	URL       string
	SHA256    string
	Size      int64
	Languages []string
	About     string
}

// WHY: if-models, the plain-data contract the engine adapters resolve their models through — no
// engine types, channels or callbacks (design.md). The model manager is the only code that
// reaches the network for models.
type Catalog interface {
	Get(name string) (Model, bool)
	List() []Model
	Ensure(ctx context.Context, name string) (string, error)
}

// WHY: the models the app downloads on first use — speech-to-text (whisper) and voice activity
// detection (silero). The checksums and sizes are the ones Hugging Face reports for the files
// (the x-linked-etag and x-linked-size headers); they are the same pins agentic-office ships,
// so a model already on disk is reused, never re-downloaded or second-guessed.
var catalog = []Model{
	{
		Name: "whisper-small", File: "ggml-small.bin",
		URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small.bin",
		SHA256: "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b",
		Size:   487601967,
		About:  "speech-to-text, fast and multilingual; real time on a CPU",
	},
	{
		Name: "whisper-large-v3-turbo", File: "ggml-large-v3-turbo.bin",
		URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo.bin",
		SHA256: "1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69",
		Size:   1624555275,
		About:  "speech-to-text, accurate and multilingual; needs a GPU for live use",
	},
	{
		// WHY: the source is pinned to a commit of a repository that is not part of whisper.cpp,
		// so the file can move under it; the checksum is the real guard.
		Name: "whisper-large-v3-turbo-german", File: "ggml-large-v3-turbo-german.bin",
		URL:       "https://huggingface.co/cstr/whisper-large-v3-turbo-german-ggml/resolve/d9431a78952938533dc46e75395a9b0b7237fa69/ggml-model.bin",
		SHA256:    "6eb2e025198a6cbac7bdb1e86e278f5de002e583aae7bdfcf5183ef8da16decd",
		Size:      1624555275,
		Languages: []string{"de"},
		About:     "speech-to-text, accurate and fine-tuned for German; needs a GPU for live use",
	},
	{
		Name: "silero-v6.2.0", File: "ggml-silero-v6.2.0.bin",
		URL:    "https://huggingface.co/ggml-org/whisper-vad/resolve/main/ggml-silero-v6.2.0.bin",
		SHA256: "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987",
		Size:   885098,
		About:  "voice activity detection",
	},
	{
		// WHY: the German voice — the practice sentence is spoken in the target language. The
		// config entry travels with it: piper discovers the config next to the model, and the
		// config carries the sample rate and the phoneme map, so the engine needs it as much as
		// the model. The pins are the same files agentic-office ships.
		Name:      "de_DE-thorsten-medium",
		File:      "de_DE-thorsten-medium.onnx",
		URL:       "https://huggingface.co/rhasspy/piper-voices/resolve/main/de/de_DE/thorsten/medium/de_DE-thorsten-medium.onnx",
		SHA256:    "fd270eb3d1ebf91d763f8a0f949b1b1bebdfefaea18c3aaf8577dd34536e064f",
		Size:      63221984,
		Languages: []string{"de"},
		About:     "German voice — piper thorsten, medium quality",
	},
	{
		Name:      "de_DE-thorsten-medium.json",
		File:      "de_DE-thorsten-medium.onnx.json",
		URL:       "https://huggingface.co/rhasspy/piper-voices/resolve/main/de/de_DE/thorsten/medium/de_DE-thorsten-medium.onnx.json",
		SHA256:    "e5bb7410dcbbcc0be6f4544f6bc66612b315ab5cb3099ec44bb46d860bc7cca9",
		Size:      6455,
		Languages: []string{"de"},
		About:     "German voice config — piper thorsten, medium quality",
	},
	{
		// WHY: the English voice — the guidance (feedback and scenario) is spoken in the mother
		// tongue.
		Name:      "en_US-lessac-medium",
		File:      "en_US-lessac-medium.onnx",
		URL:       "https://huggingface.co/rhasspy/piper-voices/resolve/main/en/en_US/lessac/medium/en_US-lessac-medium.onnx",
		SHA256:    "5efe09e69902187827af646e1a6e9d269dee769f9877d17b16b1b46eeaaf019f",
		Size:      63201294,
		Languages: []string{"en"},
		About:     "English voice — piper lessac, medium quality",
	},
	{
		Name:      "en_US-lessac-medium.json",
		File:      "en_US-lessac-medium.onnx.json",
		URL:       "https://huggingface.co/rhasspy/piper-voices/resolve/main/en/en_US/lessac/medium/en_US-lessac-medium.onnx.json",
		SHA256:    "efe19c417bed055f2d69908248c6ba650fa135bc868b0e6abb3da181dab690a0",
		Size:      4885,
		Languages: []string{"en"},
		About:     "English voice config — piper lessac, medium quality",
	},
	{
		// WHY: the Spanish voice — the pair is configuration (i18n), so a Spanish target speaks
		// its practice sentence in Spanish. The pins are verified against the files themselves:
		// the onnx sha256 is the LFS object id Hugging Face reports, the config hashed from its
		// download. Downloads stay lazy, so a pair that never names Spanish never fetches it.
		Name:      "es_ES-sharvard-medium",
		File:      "es_ES-sharvard-medium.onnx",
		URL:       "https://huggingface.co/rhasspy/piper-voices/resolve/main/es/es_ES/sharvard/medium/es_ES-sharvard-medium.onnx",
		SHA256:    "234dc4cf0fdb53ccb76b9b2c4d7ef1330364762674c1b78c1b62d8608c528a54",
		Size:      76753841,
		Languages: []string{"es"},
		About:     "Spanish voice — piper sharvard, medium quality",
	},
	{
		Name:      "es_ES-sharvard-medium.json",
		File:      "es_ES-sharvard-medium.onnx.json",
		URL:       "https://huggingface.co/rhasspy/piper-voices/resolve/main/es/es_ES/sharvard/medium/es_ES-sharvard-medium.onnx.json",
		SHA256:    "c3d92a576c2fb5ac5120c9feeb6dd09e6577a564e20c75b91981ee1ceb441a90",
		Size:      6160,
		Languages: []string{"es"},
		About:     "Spanish voice config — piper sharvard, medium quality",
	},
}
