// Package console formats CLI messages, styling them only for terminals.
package console

import (
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"

	labelError   = "error:"
	labelWarning = "warning:"
	successMark  = "✓"
	indent       = "  "
)

// Printer writes labeled messages to one stream.
type Printer struct {
	writer io.Writer
	styled bool
}

// New returns a Printer that styles output only when writer is a terminal,
// NO_COLOR is unset or empty, and TERM is not "dumb".
func New(writer io.Writer) *Printer {
	file, isFile := writer.(*os.File)
	terminal := isFile && term.IsTerminal(int(file.Fd()))
	return &Printer{writer: writer, styled: stylingEnabled(terminal, os.Getenv)}
}

func stylingEnabled(terminal bool, getenv func(string) string) bool {
	return terminal && getenv("NO_COLOR") == "" && getenv("TERM") != "dumb"
}

// Error writes err with an error label, indenting continuation lines.
func (printer *Printer) Error(err error) error {
	return printer.labeled(printer.style(labelError, ansiBold+ansiRed), err.Error())
}

// Warnings writes each warning with a warning label, followed by one blank
// line that separates them from the next result or error.
func (printer *Printer) Warnings(warnings []string) error {
	if len(warnings) == 0 {
		return nil
	}
	label := printer.style(labelWarning, ansiBold+ansiYellow)
	for _, warning := range warnings {
		if err := printer.labeled(label, warning); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(printer.writer)
	return err
}

// Success writes a completed result, marked only when styled.
func (printer *Printer) Success(format string, args ...any) error {
	_, err := fmt.Fprintln(printer.writer, printer.MarkSuccess(fmt.Sprintf(format, args...)))
	return err
}

// MarkSuccess prefixes a completed result with a mark when styled.
func (printer *Printer) MarkSuccess(message string) string {
	if !printer.styled {
		return message
	}
	return printer.style(successMark, ansiBold+ansiGreen) + " " + message
}

// Hint writes an indented note, such as why an answer was not accepted.
func (printer *Printer) Hint(message string) error {
	_, err := fmt.Fprintln(printer.writer, indent+printer.style(message, ansiYellow))
	return err
}

// Prompt asks a question on the current line, showing the current answer.
func (printer *Printer) Prompt(question, current string) error {
	_, err := fmt.Fprintf(printer.writer, "%s [%s]: ", question, current)
	return err
}

// Line writes an unlabeled message.
func (printer *Printer) Line(format string, args ...any) error {
	_, err := fmt.Fprintf(printer.writer, format+"\n", args...)
	return err
}

// Bold emphasizes a path, name, or command within a message.
func (printer *Printer) Bold(text string) string {
	return printer.style(text, ansiBold)
}

// Dim de-emphasizes a hint within a message.
func (printer *Printer) Dim(text string) string {
	return printer.style(text, ansiDim)
}

func (printer *Printer) style(text, codes string) string {
	if !printer.styled {
		return text
	}
	return codes + text + ansiReset
}

func (printer *Printer) labeled(label, message string) error {
	message = strings.ReplaceAll(strings.TrimRight(message, "\n"), "\n", "\n"+indent)
	_, err := fmt.Fprintln(printer.writer, label+" "+message)
	return err
}

// Count formats n with the singular or plural noun.
func Count(n int, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", n, plural)
}
