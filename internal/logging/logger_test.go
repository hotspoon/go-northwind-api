package logging

import (
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func TestInitLoggerWithoutWritableFile(t *testing.T) {
	previous, previousGlobal, previousTimeFormat := Logger, log.Logger, zerolog.TimeFieldFormat
	t.Cleanup(func() {
		Logger, log.Logger, zerolog.TimeFieldFormat = previous, previousGlobal, previousTimeFormat
	})
	for _, path := range []string{"", filepath.Join(t.TempDir(), "missing", "app.log")} {
		if file := InitLogger(path); file != nil {
			file.Close()
			t.Fatalf("unexpected file for log path %q", path)
		}
		log.Info().Msg("stdout logger ready")
	}
}
