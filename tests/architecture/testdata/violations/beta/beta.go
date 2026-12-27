// WHY: violation fixture — bb-beta uses the inside of bb-alpha, and only a blank import keeps its
// relation to if-alpha alive.
package beta

import (
	"example.com/violations/alpha/inner"
	_ "example.com/violations/alpha/port"
)

type Beta struct{ inner.Inner }
