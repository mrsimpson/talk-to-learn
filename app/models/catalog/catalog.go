package catalog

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
