package utils

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/log"
	"github.com/mattn/go-isatty"
)

type terminalStatusWriter struct {
	output  io.Writer
	enabled bool
	mu      sync.Mutex
	status  string
}

func newTerminalStatusWriter(output io.Writer, enabled bool) *terminalStatusWriter {
	return &terminalStatusWriter{output: output, enabled: enabled}
}

func (w *terminalStatusWriter) Fd() uintptr {
	if file, ok := w.output.(interface{ Fd() uintptr }); ok {
		return file.Fd()
	}
	return ^uintptr(0)
}

func (w *terminalStatusWriter) Read(p []byte) (int, error) {
	if reader, ok := w.output.(io.Reader); ok {
		return reader.Read(p)
	}
	return 0, fmt.Errorf("terminal status writer output does not support reading")
}

func (w *terminalStatusWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.enabled && w.status != "" {
		if _, err := io.WriteString(w.output, "\r\033[2K"); err != nil {
			return 0, err
		}
	}

	n, err := w.output.Write(p)
	if err != nil {
		return n, err
	}
	if w.enabled && w.status != "" {
		_, err = fmt.Fprintf(w.output, "\r%s", w.status)
	}
	return n, err
}

func (w *terminalStatusWriter) SetStatus(status string) error {
	if !w.enabled {
		return nil
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if w.status == status {
		return nil
	}
	if w.status != "" {
		if _, err := io.WriteString(w.output, "\r\033[2K"); err != nil {
			return err
		}
	}
	if status != "" {
		if _, err := fmt.Fprintf(w.output, "\r%s", status); err != nil {
			w.status = ""
			return err
		}
	}
	w.status = status
	return nil
}

var loggerOutput = newTerminalStatusWriter(
	os.Stderr,
	isatty.IsTerminal(os.Stderr.Fd()) || isatty.IsCygwinTerminal(os.Stderr.Fd()),
)

func terminalStatusEnabled() bool {
	return loggerOutput.enabled
}

func setTerminalStatus(status string) error {
	return loggerOutput.SetStatus(status)
}

func marketplaceLoggerStyles() *log.Styles {
	styles := log.DefaultStyles()
	diagnosticFieldStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81"))
	for _, key := range []string{"PHASE", "STATE", "CHECKED", "DISABLED", "ENABLED"} {
		styles.Keys[key] = diagnosticFieldStyle
		styles.Values[key] = diagnosticFieldStyle
	}
	return styles
}

var Logger = log.NewWithOptions(loggerOutput, log.Options{
	ReportTimestamp: true,
	TimeFormat:      time.Kitchen,
	Prefix:          "marketplace",
})

func init() {
	Logger.SetStyles(marketplaceLoggerStyles())
}
