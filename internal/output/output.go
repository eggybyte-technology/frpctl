package output

import (
	"fmt"
	"io"
	"os"
)

type Output struct {
	writer io.Writer
}

func New() *Output {
	return &Output{
		writer: os.Stdout,
	}
}

func (o *Output) Info(format string, args ...interface{}) {
	fmt.Fprintf(o.writer, format+"\n", args...)
}

func (o *Output) Success(format string, args ...interface{}) {
	fmt.Fprintf(o.writer, "✓ "+format+"\n", args...)
}

func (o *Output) Error(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "✗ "+format+"\n", args...)
}

func (o *Output) Warning(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "⚠ "+format+"\n", args...)
}

func (o *Output) Step(format string, args ...interface{}) {
	fmt.Fprintf(o.writer, "→ "+format+"\n", args...)
}

func (o *Output) Progress(format string, args ...interface{}) {
	fmt.Fprintf(o.writer, "\r"+format, args...)
}

func (o *Output) ProgressDone(format string, args ...interface{}) {
	fmt.Fprintf(o.writer, "\r"+format+"\n", args...)
}

var defaultOutput = New()

func Info(format string, args ...interface{}) {
	defaultOutput.Info(format, args...)
}

func Success(format string, args ...interface{}) {
	defaultOutput.Success(format, args...)
}

func Error(format string, args ...interface{}) {
	defaultOutput.Error(format, args...)
}

func Warning(format string, args ...interface{}) {
	defaultOutput.Warning(format, args...)
}

func Step(format string, args ...interface{}) {
	defaultOutput.Step(format, args...)
}

func Progress(format string, args ...interface{}) {
	defaultOutput.Progress(format, args...)
}

func ProgressDone(format string, args ...interface{}) {
	defaultOutput.ProgressDone(format, args...)
}
