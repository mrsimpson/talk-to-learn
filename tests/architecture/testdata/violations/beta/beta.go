// Package beta (bb-beta) requires if-alpha but uses the inside of bb-alpha (alpha/inner) instead
// of the contract package, and never imports the contract package: two violations.
package beta

import _ "example.com/violations/alpha/inner"
