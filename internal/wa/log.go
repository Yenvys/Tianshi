package wa

import (
	"fmt"
	"io"
	"time"

	waLog "go.mau.fi/whatsmeow/util/log"
)

// logger menulis log whatsmeow ke out, karena bawaannya selalu ke stdout dan itu merusak TUI dan --json.
type logger struct {
	out   io.Writer
	debug bool
	name  string
}

func (l *logger) print(level, msg string, args []any) {
	fmt.Fprintf(l.out, "%s [%s %s] %s\n", time.Now().Format("15:04:05"), l.name, level, fmt.Sprintf(msg, args...))
}

func (l *logger) Errorf(msg string, args ...any) { l.print("ERROR", msg, args) }
func (l *logger) Warnf(msg string, args ...any) {
	if l.debug {
		l.print("WARN", msg, args)
	}
}
func (l *logger) Infof(msg string, args ...any) {
	if l.debug {
		l.print("INFO", msg, args)
	}
}
func (l *logger) Debugf(msg string, args ...any) {
	if l.debug {
		l.print("DEBUG", msg, args)
	}
}
func (l *logger) Sub(module string) waLog.Logger {
	return &logger{l.out, l.debug, l.name + "/" + module}
}
