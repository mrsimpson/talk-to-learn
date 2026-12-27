package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/models/catalog"
)

// WHY: the catalogue is the app's contract with the engine adapters — a name, a file, a pinned
// checksum and a size each. A drifted pin would make a good download look corrupt (or a corrupt
// one look good), so the exact pins are pinned here. The TTS voices carry their language: the
// tutor speaks the guidance in the mother tongue and the practice sentence in the target, and a
// voice without its language would guess.
func TestCataloguePinsTheSpeechModels(t *testing.T) {
	m := New(filepath.Join(t.TempDir(), "models"), nil)
	cases := []struct {
		name      string
		file      string
		sha       string
		size      int64
		languages []string
	}{
		{"whisper-small", "ggml-small.bin", "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b", 487601967, nil},
		{"whisper-large-v3-turbo", "ggml-large-v3-turbo.bin", "1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69", 1624555275, nil},
		{"whisper-large-v3-turbo-german", "ggml-large-v3-turbo-german.bin", "6eb2e025198a6cbac7bdb1e86e278f5de002e583aae7bdfcf5183ef8da16decd", 1624555275, []string{"de"}},
		{"silero-v6.2.0", "ggml-silero-v6.2.0.bin", "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987", 885098, nil},
		{"de_DE-thorsten-medium", "de_DE-thorsten-medium.onnx", "fd270eb3d1ebf91d763f8a0f949b1b1bebdfefaea18c3aaf8577dd34536e064f", 63221984, []string{"de"}},
		{"de_DE-thorsten-medium.json", "de_DE-thorsten-medium.onnx.json", "e5bb7410dcbbcc0be6f4544f6bc66612b315ab5cb3099ec44bb46d860bc7cca9", 6455, []string{"de"}},
		{"en_US-lessac-medium", "en_US-lessac-medium.onnx", "5efe09e69902187827af646e1a6e9d269dee769f9877d17b16b1b46eeaaf019f", 63201294, []string{"en"}},
		{"en_US-lessac-medium.json", "en_US-lessac-medium.onnx.json", "efe19c417bed055f2d69908248c6ba650fa135bc868b0e6abb3da181dab690a0", 4885, []string{"en"}},
		// WHY: the pair is configuration (i18n) — a Spanish target needs a Spanish voice, so the
		// catalogue carries one. The pins are verified against the files themselves: the onnx sha256
		// is the LFS object id Hugging Face reports and the config was hashed from the download.
		{"es_ES-sharvard-medium", "es_ES-sharvard-medium.onnx", "234dc4cf0fdb53ccb76b9b2c4d7ef1330364762674c1b78c1b62d8608c528a54", 76753841, []string{"es"}},
		{"es_ES-sharvard-medium.json", "es_ES-sharvard-medium.onnx.json", "c3d92a576c2fb5ac5120c9feeb6dd09e6577a564e20c75b91981ee1ceb441a90", 6160, []string{"es"}},
	}
	for _, c := range cases {
		got, ok := m.Get(c.name)
		if !ok {
			t.Fatalf("Get(%q) = false, want a catalogue model", c.name)
		}
		if got.File != c.file || got.SHA256 != c.sha || got.Size != c.size {
			t.Errorf("Get(%q) = %+v, want file %q sha %q size %d", c.name, got, c.file, c.sha, c.size)
		}
		if c.languages != nil && !reflect.DeepEqual(got.Languages, c.languages) {
			t.Errorf("Get(%q) languages = %v, want %v", c.name, got.Languages, c.languages)
		}
		if got.URL == "" || got.About == "" {
			t.Errorf("Get(%q) = %+v, want a source and a description", c.name, got)
		}
	}
	if _, ok := m.Get("no-such-model"); ok {
		t.Error("Get of an unknown name = true, want false")
	}
	if len(m.List()) != len(cases) {
		t.Errorf("List = %d models, want %d", len(m.List()), len(cases))
	}
}

// WHY: a tiny test model with a real checksum exercises the download path without fetching a
// hundreds-of-megabytes model.
func testModel(t *testing.T, srvURL string, content []byte) catalog.Model {
	t.Helper()
	sum := sha256.Sum256(content)
	return catalog.Model{Name: "test", File: "test.bin", URL: srvURL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(content))}
}

func serveBytes(t *testing.T, content []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(content)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDownloadVerifiesTheChecksumAndWritesTheFile(t *testing.T) {
	content := []byte("ggml model bytes, tiny")
	srv := serveBytes(t, content)
	dir := t.TempDir()
	model := testModel(t, srv.URL, content)

	path, err := download(context.Background(), srv.Client(), model, filepath.Join(dir, model.File))
	if err != nil {
		t.Fatalf("download = %v, want the verified path", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if string(got) != string(content) {
		t.Errorf("downloaded %q, want %q", got, content)
	}
	if _, err := os.Stat(filepath.Join(dir, model.File+".part")); !os.IsNotExist(err) {
		t.Errorf("a .part temp file survived a successful download: %v", err)
	}
}

// WHY: the checksum is the whole guard — a download that does not match the pin is thrown away,
// never renamed into place, or an engine would load a file nobody verified.
func TestDownloadDiscardsAChecksumMismatch(t *testing.T) {
	srv := serveBytes(t, []byte("some bytes"))
	dir := t.TempDir()
	model := testModel(t, srv.URL, []byte("some bytes"))
	model.SHA256 = strings.Repeat("0", 64) // WHY: a pin that can never match, so the download must be rejected

	_, err := download(context.Background(), srv.Client(), model, filepath.Join(dir, model.File))
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("download = %v, want a checksum error", err)
	}
	if _, err := os.Stat(filepath.Join(dir, model.File)); !os.IsNotExist(err) {
		t.Error("a mismatched download was kept at the model path")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Errorf("a temp file %q survived a discarded download", e.Name())
		}
	}
}

func TestEnsureDownloadsWhenTheModelIsMissing(t *testing.T) {
	content := []byte("tiny model")
	srv := serveBytes(t, content)
	dir := t.TempDir()
	m := &Manager{dir: dir, client: srv.Client(), models: []catalog.Model{testModel(t, srv.URL, content)}}

	path, err := m.Ensure(context.Background(), "test")
	if err != nil {
		t.Fatalf("Ensure = %v, want the downloaded path", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(content) {
		t.Errorf("Ensure wrote %q (err %v), want %q", got, err, content)
	}
}

// WHY: a model already on disk was verified when it arrived, so Ensure must not re-download or
// re-hash it — the start-up latency budget is for the model, not the checksum.
func TestEnsureSkipsAModelThatIsAlreadyThere(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.bin"), []byte("already here"), 0o644); err != nil {
		t.Fatal(err)
	}
	// WHY: a server that fails the test if it is ever called — the file is present, so nothing
	// may be downloaded.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("Ensure downloaded a model that was already on disk")
	}))
	t.Cleanup(srv.Close)
	m := &Manager{dir: dir, client: srv.Client(), models: []catalog.Model{testModel(t, srv.URL, []byte("x"))}}

	path, err := m.Ensure(context.Background(), "test")
	if err != nil {
		t.Fatalf("Ensure = %v, want the existing path", err)
	}
	if want := filepath.Join(dir, "test.bin"); path != want {
		t.Errorf("Ensure = %q, want %q", path, want)
	}
}

func TestEnsureRejectsAnUnknownModel(t *testing.T) {
	m := New(t.TempDir(), nil)
	if _, err := m.Ensure(context.Background(), "no-such-model"); err == nil {
		t.Fatal("Ensure of an unknown model = nil error, want a visible rejection")
	}
}

// WHY: a cancelled context must stop the download, not leave a half-written file at the model
// path — the engine must never load a partial model.
func TestEnsureStopsWhenTheContextIsDone(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-block
	}))
	t.Cleanup(func() { close(block); srv.Close() })
	dir := t.TempDir()
	m := &Manager{dir: dir, client: srv.Client(), models: []catalog.Model{testModel(t, srv.URL, []byte("x"))}}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.Ensure(ctx, "test"); err == nil {
		t.Fatal("Ensure with a cancelled context = nil error, want the cancellation")
	}
	if _, err := os.Stat(filepath.Join(dir, "test.bin")); !os.IsNotExist(err) {
		t.Error("a cancelled download left a file at the model path")
	}
}
