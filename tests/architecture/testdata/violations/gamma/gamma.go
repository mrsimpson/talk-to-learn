// Package gamma (bb-gamma) uses the package of alpha without requiring it (violation), and the
// package that holds the contract of if-omega, which it requires (allowed).
package gamma

import (
	_ "example.com/violations/alpha"
	_ "example.com/violations/omega/one"
)
