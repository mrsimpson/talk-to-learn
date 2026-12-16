// WHY: violation fixture — bb-gamma uses alpha's package without requiring it; the contract
// package of the if-omega it requires is allowed.
package gamma

import (
	_ "example.com/violations/alpha"
	_ "example.com/violations/omega/one"
)
