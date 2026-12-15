package errors

import "fmt"

// ErrServerExited is returned by a task handler when the process is shutting down
// so the worker can requeue the task instead of marking it failed.
var ErrServerExited = fmt.Errorf("server exited")
