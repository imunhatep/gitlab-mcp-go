package internal

import (
	"bytes"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
)

func TestSetupLoggingTagsService(t *testing.T) {
	oldLogger, oldLevel := log.Logger, zerolog.GlobalLevel()
	t.Cleanup(func() {
		log.Logger = oldLogger
		zerolog.SetGlobalLevel(oldLevel)
	})

	SetupLogging(3, "gitlab-mcp-b")

	// Redirect to a buffer while preserving the persistent context fields
	// (Output copies the logger, keeping the "service" field).
	var buf bytes.Buffer
	log.Logger = log.Logger.Output(&buf)
	log.Info().Msg("[mcp] response")

	assert.Contains(t, buf.String(), `"service":"gitlab-mcp-b"`)
	assert.Contains(t, buf.String(), "[mcp] response")
}

func TestSetupLoggingLevel(t *testing.T) {
	oldLevel := zerolog.GlobalLevel()
	t.Cleanup(func() { zerolog.SetGlobalLevel(oldLevel) })

	SetupLogging(5, "x")
	assert.Equal(t, zerolog.TraceLevel, zerolog.GlobalLevel())

	SetupLogging(1, "x")
	assert.Equal(t, zerolog.ErrorLevel, zerolog.GlobalLevel())
}
