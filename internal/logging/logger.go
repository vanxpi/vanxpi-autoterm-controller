package logging

import (
	"context"
	"encoding/base64"
	"io"
	"os"
	"strings"

	clog "github.com/charmbracelet/log"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/app"
)

// Logger is the small interface used by the codebase. It mirrors the
// subset of methods we relied on from zap.SugaredLogger so callers don't
// need to change.
type Logger interface {
	Fatalf(format string, args ...interface{})
	Errorw(msg string, keyvals ...interface{})
	Infow(msg string, keyvals ...interface{})
	Debugw(msg string, keyvals ...interface{})
	Infof(format string, args ...interface{})
	Debugf(format string, args ...interface{})
	With(keyvals ...interface{}) Logger
}

// sugared is a thin wrapper around github.com/charmbracelet/log.Logger
// that implements the above Logger interface.
type sugared struct{ l *clog.Logger }

func (s *sugared) Fatalf(format string, args ...interface{}) { s.l.Fatalf(format, args...) }
func (s *sugared) Errorw(msg string, keyvals ...interface{}) { s.l.Error(msg, keyvals...) }
func (s *sugared) Infow(msg string, keyvals ...interface{})  { s.l.Info(msg, keyvals...) }
func (s *sugared) Debugw(msg string, keyvals ...interface{}) { s.l.Debug(msg, keyvals...) }
func (s *sugared) Infof(format string, args ...interface{})  { s.l.Infof(format, args...) }
func (s *sugared) Debugf(format string, args ...interface{}) { s.l.Debugf(format, args...) }
func (s *sugared) With(keyvals ...interface{}) Logger        { return &sugared{l: s.l.With(keyvals...)} }

// package-level logger. Defaults to a no-op logger so callers can invoke
// logging before Init() is called (tests, early startup).
var logger Logger = func() Logger {
	l := clog.New(os.Stderr)
	l.SetOutput(io.Discard)
	return &sugared{l: l}
}()

// Init initializes the global logger using charmbracelet/log.
// level: debug|info|warn|error
// format: json|console
func Init(level, format string) error {
	l := clog.New(os.Stderr)
	// map format
	if strings.ToLower(format) == "json" {
		l.SetFormatter(clog.JSONFormatter)
	} else if strings.ToLower(format) == "logfmt" {
		l.SetFormatter(clog.LogfmtFormatter)
	} else {
		l.SetFormatter(clog.TextFormatter)
	}

	// map level
	lvl, err := clog.ParseLevel(level)
	if err != nil {
		lvl = clog.InfoLevel
	}
	// If DEBUG env var is set, prefer debug level
	if app.IsDebug() {
		lvl = clog.DebugLevel
	}
	l.SetLevel(lvl)

	// enable timestamp by default
	l.SetReportTimestamp(true)

	logger = &sugared{l: l}
	return nil
}

// L returns the global logger interface (never nil).
func L() Logger { return logger }

// C returns a logger pre-attached with the `component` field.
func C(component string) Logger { return logger.With("component", component) }

// OriginLogger returns a logger pre-attached with the `handler` and
// `component` fields for convenience. The name `OriginLogger` emphasizes
// this is the logger for a particular origin/handler.
func OriginLogger(name string) Logger { return C("handler").With("handler", name) }

// LogErrWithRaw logs an error event for a specific handler and optionally
// includes a base64-encoded raw payload for easier copy/paste debugging.
func LogErrWithRaw(handler string, event string, err error, raw []byte) {
	l := OriginLogger(handler)
	if err != nil {
		l.Errorw(event, "error", err)
	} else {
		l.Infow(event)
	}
	if len(raw) > 0 {
		l.Infow("raw_response", "resp_b64", base64.StdEncoding.EncodeToString(raw))
	}
}

// LogErrWithRawLogger logs an error event using an existing Logger instance
// and optionally includes a base64-encoded raw payload for easier debugging.
func LogErrWithRawLogger(l Logger, event string, err error, raw []byte) {
	if err != nil {
		l.Errorw(event, "error", err)
	} else {
		l.Infow(event)
	}
	if len(raw) > 0 {
		l.Infow("raw_response", "resp_b64", base64.StdEncoding.EncodeToString(raw))
	}
}

// WithOrigin returns a new context containing the origin name.
func WithOrigin(ctx context.Context, name string) context.Context {
	type originKeyType struct{}
	var originKey = originKeyType{}
	return context.WithValue(ctx, originKey, name)
}

// OriginFromContext returns the origin name stored in ctx, or empty string.
func OriginFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	type originKeyType struct{}
	var originKey = originKeyType{}
	if v := ctx.Value(originKey); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
