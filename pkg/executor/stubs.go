// pkg/executor/stubs.go
// Stub implementations for DDL executors that are not yet implemented.
package executor

import (
	"errors"
)

// ErrNotImplemented is returned for DDL statements that are not yet implemented.
var ErrNotImplemented = errors.New("not yet implemented")
