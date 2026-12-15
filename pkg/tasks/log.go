package tasks

import (
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// LogForTask returns a logger tagged with the task being processed.
func LogForTask(taskID, typename, requestID string) *zerolog.Logger {
	logger := log.Logger.With().
		Str("task_type", typename).
		Str("task_id", taskID).
		Str(config.RequestIdLoggingKey, requestID).
		Logger()
	return &logger
}
