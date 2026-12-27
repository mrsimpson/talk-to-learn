// WHY: violation fixture — bb-stranger requires the helper, which does not name it.
package stranger

import "example.com/violations/helper"

type Stranger struct{ helper.Helper }
