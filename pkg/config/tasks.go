package config

const (
	TaskStatusRunning   = "running"   // Task is running
	TaskStatusFailed    = "failed"    // Task has failed
	TaskStatusCompleted = "completed" // Task has completed
	TaskStatusCanceled  = "canceled"  // Task has been canceled
	TaskStatusPending   = "pending"   // Task is waiting to be started
)

// RequeueableTasks lists task types whose failed rows are returned to the queue.
// No task types are registered yet.
var RequeueableTasks = []string{}
