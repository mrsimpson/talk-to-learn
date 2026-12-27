package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/mrsimpson/talk-to-learn/app/models/catalog"
)

type Manager struct {
	dir    string
	client *http.Client
	models []catalog.Model
	// WHY: a download can take minutes, so the caller must be able to say that it runs.
	onDownload func(catalog.Model)
}

// WHY: the compile pin — the composition root sees the port (if-models), never the concrete
// manager, so a drifted method fails here and not at a call site.
var _ catalog.Catalog = (*Manager)(nil)

func New(dir string, onDownload func(catalog.Model)) *Manager {
	return &Manager{dir: dir, client: http.DefaultClient, models: pinned, onDownload: onDownload}
}

func (m *Manager) Get(name string) (catalog.Model, bool) {
	for _, model := range m.models {
		if model.Name == name {
			return model, true
		}
	}
	return catalog.Model{}, false
}

func (m *Manager) List() []catalog.Model {
	return append([]catalog.Model{}, m.models...)
}

// WHY: an existing file is returned as is — the check is presence, not checksum, because a model
// already on disk was verified when it arrived and re-hashing hundreds of megabytes on every
// start would cost the latency budget for nothing.
func (m *Manager) Ensure(ctx context.Context, name string) (string, error) {
	model, ok := m.Get(name)
	if !ok {
		return "", fmt.Errorf("models: unknown model %q", name)
	}
	path := filepath.Join(m.dir, model.File)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if m.onDownload != nil {
		m.onDownload(model)
	}
	return download(ctx, m.client, model, path)
}

// WHY: every download goes to its own temporary file and is verified against the pinned checksum
// before it is renamed into place, so a partial, truncated or tampered download never becomes the
// model an engine loads — the file is thrown away and the mismatch reported. The temporary file
// is removed on every path that does not end in the rename.
func download(ctx context.Context, client *http.Client, model catalog.Model, path string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("models: create model dir: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), model.File+".*.part")
	if err != nil {
		return "", fmt.Errorf("models: create temp file: %w", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, model.URL, nil)
	if err != nil {
		_ = f.Close()
		return "", fmt.Errorf("models: build request: %w", err)
	}
	res, err := client.Do(req)
	if err != nil {
		_ = f.Close()
		return "", fmt.Errorf("models: download %s: %w", model.Name, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		_ = f.Close()
		return "", fmt.Errorf("models: download %s from %s: %s", model.Name, model.URL, res.Status)
	}

	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, hash), res.Body); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("models: download %s: %w", model.Name, err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("models: close %s: %w", model.Name, err)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != model.SHA256 {
		return "", fmt.Errorf("models: %s: checksum %s, expected %s; the file was discarded", model.Name, got, model.SHA256)
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", fmt.Errorf("models: move %s into place: %w", model.Name, err)
	}
	return path, nil
}
