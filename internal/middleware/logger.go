package middleware

import (
	"log"
	"net/http"
	"os"
	"runtime"
	"strings"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

type redactingLogFormatter struct {
	base chimiddleware.LogFormatter
}

func (f redactingLogFormatter) NewLogEntry(r *http.Request) chimiddleware.LogEntry {
	const passwordResetPrefix = "/wachtwoord-reset/"
	if !strings.HasPrefix(r.URL.Path, passwordResetPrefix) {
		return f.base.NewLogEntry(r)
	}

	// Clone only the request passed to the log formatter: the route handler
	// still needs the original token from the path.
	clone := r.Clone(r.Context())
	clone.URL.Path = passwordResetPrefix + "redacted"
	clone.URL.RawPath = ""
	clone.URL.RawQuery = ""
	clone.RequestURI = clone.URL.RequestURI()
	return f.base.NewLogEntry(clone)
}

func newRequestLogger(logger chimiddleware.LoggerInterface) func(http.Handler) http.Handler {
	return chimiddleware.RequestLogger(redactingLogFormatter{
		base: &chimiddleware.DefaultLogFormatter{
			Logger:  logger,
			NoColor: runtime.GOOS == "windows",
		},
	})
}

// RequestLogger logs requests like Chi's default logger, but redacts the
// single-use token in password-reset URLs so access logs cannot leak it.
func RequestLogger() func(http.Handler) http.Handler {
	return newRequestLogger(log.New(os.Stdout, "", log.LstdFlags))
}
