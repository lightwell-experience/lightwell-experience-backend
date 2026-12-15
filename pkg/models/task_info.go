package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// TaskInfo is a row from the tasks table, shared by the queue and worker.
type TaskInfo struct {
	Id              uuid.UUID
	Typename        string
	Payload         json.RawMessage
	OrgId           string
	AccountId       string
	ObjectUUID      uuid.UUID
	ObjectType      *string
	Dependencies    []string
	Dependents      []string
	Token           uuid.UUID
	Queued          *time.Time
	Started         *time.Time
	Finished        *time.Time
	Error           *string
	Status          string
	RequestID       string
	Retries         int
	NextRetryTime   *time.Time
	Priority        int
	CancelAttempted bool
}
