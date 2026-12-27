// WHY: violation fixture — bb-two uses its sibling without requiring it.
package two

import "example.com/violations/omega/one"

type Two struct{ one.One }
