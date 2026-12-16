// WHY: violation fixture — bb-two uses its sibling one's package without requiring it.
package two

import _ "example.com/violations/omega/one"
