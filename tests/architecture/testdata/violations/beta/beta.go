// WHY: violation fixture — bb-beta requires if-alpha but uses alpha/inner instead of the
// contract package and never imports the contract: an import violation and a requires violation.
package beta

import _ "example.com/violations/alpha/inner"
