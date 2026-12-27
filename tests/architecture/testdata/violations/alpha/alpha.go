// WHY: bb-alpha itself — using its own inside is allowed.
package alpha

import "example.com/violations/alpha/inner"

type Alpha struct{ inner.Inner }
