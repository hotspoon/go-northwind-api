package logging

import (
	"io"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

var Logger zerolog.Logger

// InitLogger writes to stdout and optionally adds a local file sink.
func InitLogger(logPath string) *os.File {
	zerolog.TimeFieldFormat = time.RFC3339
	var output io.Writer = os.Stdout
	var logFile *os.File
	var fileErr error
	if logPath != "" {
		console := zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}
		output = console
		logFile, fileErr = os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if fileErr == nil {
			output = io.MultiWriter(console, logFile)
		}
	}
	Logger = zerolog.New(output).With().Timestamp().Logger()
	log.Logger = Logger
	if fileErr != nil {
		log.Warn().Err(fileErr).Msg("file log tidak bisa dibuka, menggunakan stdout")
	}
	return logFile
}

// ZerologMiddleware logs HTTP requests using zerolog.
func ZerologMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		latency := time.Since(start)
		status := c.Writer.Status()

		requestID, _ := c.Get("request_id")
		username, _ := c.Get("username")

		event := Logger.Info().
			Str("method", c.Request.Method).
			Str("path", c.Request.URL.Path).
			Int("status", status).
			Dur("latency", latency).
			Str("client_ip", c.ClientIP())

		if requestID != nil {
			event = event.Str("request_id", requestID.(string))
		}
		if username != nil {
			event = event.Str("username", username.(string))
		}
		if len(c.Errors) > 0 {
			event.Str("errors", c.Errors.String())
		}
		// event.Msg("request completed")
	}
}
