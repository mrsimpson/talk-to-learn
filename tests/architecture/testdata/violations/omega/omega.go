// WHY: a parent may use its direct child, and that is NOT a violation.
package omega

import "example.com/violations/omega/one"

type Omega struct{ one.One }
