// WHY: violation fixture — bb-pure is pure and imports a third-party package outside the
// stdlib allowlist.
package pure

import _ "example.org/x"
