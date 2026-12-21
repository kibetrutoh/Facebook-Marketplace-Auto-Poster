package utils

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/mattn/go-isatty"
	"github.com/muesli/termenv"
)

func TestTerminalStatusWriterForwardsFileDescriptor(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()

	statusWriter := newTerminalStatusWriter(writer, true)
	if got, want := statusWriter.Fd(), writer.Fd(); got != want {
		t.Fatalf("Fd() = %d, want underlying descriptor %d", got, want)
	}
}

func TestTerminalStatusWriterForwardsRead(t *testing.T) {
	output := bytes.NewBufferString("terminal input")
	statusWriter := newTerminalStatusWriter(output, true)
	read := make([]byte, len("terminal input"))

	if _, err := statusWriter.Read(read); err != nil {
		t.Fatal(err)
	}
	if got := string(read); got != "terminal input" {
		t.Fatalf("Read() = %q, want %q", got, "terminal input")
	}
}

func TestTerminalStatusWriterPreservesTTYColorProfile(t *testing.T) {
	if !isatty.IsTerminal(os.Stderr.Fd()) {
		t.Skip("requires a terminal")
	}

	got := termenv.NewOutput(newTerminalStatusWriter(os.Stderr, true)).EnvColorProfile()
	want := termenv.NewOutput(os.Stderr).EnvColorProfile()
	if got != want {
		t.Fatalf("wrapped terminal color profile = %v, want %v", got, want)
	}
}

func TestDiagnosticLogFieldsAreColored(t *testing.T) {
	var output bytes.Buffer
	logger := log.NewWithOptions(&output, log.Options{})
	logger.SetColorProfile(termenv.ANSI)
	logger.SetStyles(marketplaceLoggerStyles())

	logger.Info(
		"audience checkbox state",
		"PHASE", "all_visible_selection",
		"STATE", "disabled",
		"CHECKED", false,
		"DISABLED", true,
		"ENABLED", false,
	)

	got := output.String()
	for _, field := range []string{
		"PHASE", "all_visible_selection",
		"STATE", "disabled",
		"CHECKED", "false",
		"DISABLED", "true",
		"ENABLED",
	} {
		if !strings.Contains(got, field+"\x1b[0m") {
			t.Errorf("log field %q is not styled: %q", field, got)
		}
	}
}

func TestTerminalStatusWriterRefreshesOneLine(t *testing.T) {
	var output bytes.Buffer
	writer := newTerminalStatusWriter(&output, true)

	if err := writer.SetStatus("OFFLINE_FOR=1s"); err != nil {
		t.Fatal(err)
	}
	if err := writer.SetStatus("OFFLINE_FOR=2s"); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("INFO connection restored\n")); err != nil {
		t.Fatal(err)
	}
	if err := writer.SetStatus(""); err != nil {
		t.Fatal(err)
	}

	got := output.String()
	if strings.Count(got, "\n") != 1 {
		t.Fatalf("status updates produced %d newlines, want 1: %q", strings.Count(got, "\n"), got)
	}
	if !strings.Contains(got, "\rOFFLINE_FOR=1s") ||
		!strings.Contains(got, "\r\033[2K\rOFFLINE_FOR=2s") {
		t.Fatalf("status was not refreshed in place: %q", got)
	}
	if !strings.Contains(got, "INFO connection restored\n") {
		t.Fatalf("log message was not preserved: %q", got)
	}
}

func TestTerminalStatusWriterLeavesRedirectedOutputUntouched(t *testing.T) {
	var output bytes.Buffer
	writer := newTerminalStatusWriter(&output, false)

	if err := writer.SetStatus("OFFLINE_FOR=1s"); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("INFO connection restored\n")); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); got != "INFO connection restored\n" {
		t.Fatalf("redirected output = %q, want plain log line", got)
	}
}
