// Package pure (bb-pure) is a pure building block. Purity violation: it imports a third-party
// package outside the stdlib allowlist.
package pure

import _ "example.org/x"
