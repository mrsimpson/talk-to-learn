// Package two (bb-two) uses the package of its sibling one without requiring it: a violation.
package two

import _ "example.com/violations/omega/one"
