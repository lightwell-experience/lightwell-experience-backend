package config

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	cww "github.com/lzap/cloudwatchwriter2"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const RequestIdLoggingKey = "request_id"

// HeaderRequestId is the header that carries the request ID.
const HeaderRequestId = "x-rh-insights-request-id"

// ContextRequestIDKey is the context key for the request ID carried on a task.
type ContextRequestIDKey struct{}

func ConfigureLogging() {
	var writers []io.Writer

	conf := Get()
	level, err := zerolog.ParseLevel(conf.Logging.Level)
	if err != nil {
		log.Error().Err(err).Msg("")
	}

	if conf.Logging.Console {
		consoleWriter := zerolog.NewConsoleWriter()
		consoleWriter.NoColor = !conf.Logging.Color
		writers = append(writers, consoleWriter)
	}

	if len(writers) == 0 {
		writers = append(writers, os.Stderr)
	}

	if conf.Cloudwatch.Key != "" {
		cloudWatchLogger, err := newCloudWatchLogger(conf.Cloudwatch)
		if err != nil {
			log.Fatal().Err(err).Msg("error setting up cloudwatch")
		}
		writers = append(writers, cloudWatchLogger)
	}

	log.Logger = zerolog.New(io.MultiWriter(writers...)).With().Timestamp().Logger()
	log.Logger = log.Logger.Level(level)
	zerolog.SetGlobalLevel(level)
	zerolog.DefaultContextLogger = &log.Logger
}

func newCloudWatchLogger(cwConfig Cloudwatch) (io.Writer, error) {
	if cwConfig.Region == "" || cwConfig.Group == "" || cwConfig.Stream == "" || cwConfig.Secret == "" {
		return nil, fmt.Errorf("incomplete CloudWatch configuration")
	}
	log.Info().Msgf("Configuring Cloudwatch for group %s, stream %s", cwConfig.Group, cwConfig.Stream)
	return cww.NewWithClient(newCloudWatchClient(cwConfig), 2*time.Second, cwConfig.Group, cwConfig.Stream)
}

func newCloudWatchClient(cwConfig Cloudwatch) *cloudwatchlogs.Client {
	cache := aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(
		Get().Cloudwatch.Key, cwConfig.Secret, cwConfig.Session))

	return cloudwatchlogs.New(cloudwatchlogs.Options{
		Region:      cwConfig.Region,
		Credentials: cache,
	})
}

func DefaultLogwatchStream() string {
	hostname, err := os.Hostname()
	if err != nil {
		log.Error().Err(err).Msg("Could not read hostname for CloudWatch log stream")
		return "lightwell-experience-default"
	}
	return hostname
}
