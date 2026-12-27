// WHY: violation fixture — bb-gamma uses a contract that it does not require, and an internal one.
package gamma

import (
	"example.com/violations/alpha/port"
	"example.com/violations/alpha/secret"
)

type Gamma struct {
	port.Port
	secret.Secret
}
