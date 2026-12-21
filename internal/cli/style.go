package cli

import (
	"fmt"
	"os"
	"strings"
)

const (
	ansiBold   = "1"
	ansiDim    = "2"
	ansiRed    = "31"
	ansiGreen  = "32"
	ansiYellow = "33"
	ansiCyan   = "36"
)

func utf8Locale() bool {
	for _, key := range []string{"LANG", "LC_ALL"} {
		if strings.Contains(strings.ToLower(os.Getenv(key)), "utf8") || strings.Contains(strings.ToLower(os.Getenv(key)), "utf-8") {
			return true
		}
	}
	return false
}

func markers() (check, cross, dot, undo string) {
	if utf8Locale() {
		return "✔", "✖", "•", "↩"
	}
	return "*", "x", "-", "<"
}

func isTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func forcedColor() bool {
	value := os.Getenv("FORCE_COLOR")
	return value != "" && value != "0"
}

func colorEnabled(stream *os.File) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if forcedColor() {
		return true
	}
	return isTTY(stream)
}

func paint(text string, stream *os.File, codes ...string) string {
	if !colorEnabled(stream) || len(codes) == 0 {
		return text
	}
	return "\033[" + strings.Join(codes, ";") + "m" + text + "\033[0m"
}

func Cyan(text string) string   { return paint(text, os.Stdout, ansiCyan) }
func Green(text string) string  { return paint(text, os.Stdout, ansiGreen) }
func Yellow(text string) string { return paint(text, os.Stdout, ansiYellow) }
func Bold(text string) string   { return paint(text, os.Stdout, ansiBold) }
func Dim(text string) string    { return paint(text, os.Stdout, ansiDim) }

func Heading(text string) string { return paint(text, os.Stdout, ansiBold, ansiCyan) }
func Command(text string) string { return paint(text, os.Stdout, ansiBold, ansiCyan) }
func Flag(text string) string    { return paint(text, os.Stdout, ansiYellow) }
func Path(text string) string    { return paint(text, os.Stdout, ansiCyan) }
func Step(text string) string    { return paint(text, os.Stdout, ansiCyan) }

func ErrorText(text string) string {
	_, cross, _, _ := markers()
	return paint(cross+" "+text, os.Stderr, ansiRed, ansiBold)
}

func WarningText(text string) string {
	_, _, dot, _ := markers()
	return paint(dot+" "+text, os.Stdout, ansiYellow)
}

func actionSV(verb, detail string, color string, marker string, stream *os.File, codes ...string) string {
	parts := []string{
		paint(marker, stream, codes...),
		paint(verb, stream, codes...),
		paint(detail, os.Stdout, ansiCyan),
	}
	return strings.Join(parts, " ")
}

func Created(detail string) string {
	check, _, _, _ := markers()
	return actionSV("created", detail, ansiGreen, check, os.Stdout, ansiGreen)
}

func Updated(detail string) string {
	check, _, _, _ := markers()
	return actionSV("updated", detail, ansiGreen, check, os.Stdout, ansiGreen)
}

func Migrated(detail string) string {
	check, _, _, _ := markers()
	return actionSV("migrated", detail, ansiGreen, check, os.Stdout, ansiGreen)
}

func Generated(detail string) string {
	check, _, _, _ := markers()
	return actionSV("generated", detail, ansiGreen, check, os.Stdout, ansiGreen)
}

func Built(detail string) string {
	check, _, _, _ := markers()
	return actionSV("built", detail, ansiGreen, check, os.Stdout, ansiGreen)
}

func Removed(detail string) string {
	check, _, _, _ := markers()
	return actionSV("removed", detail, ansiGreen, check, os.Stdout, ansiGreen)
}

func RolledBack(detail string) string {
	_, _, _, undo := markers()
	return actionSV("rolled back", detail, ansiYellow, undo, os.Stdout, ansiYellow)
}

func Skipped(detail string) string {
	_, _, dot, _ := markers()
	return actionSV("skipped", detail, ansiYellow, dot, os.Stdout, ansiYellow)
}

func Nothing(detail string) string {
	_, _, dot, _ := markers()
	return paint(dot, os.Stdout, ansiDim) + " " + paint(detail, os.Stdout, ansiDim)
}

func MigrationStatusLine(state, filename string) string {
	color := ansiYellow
	if state == "up" {
		color = ansiGreen
	}
	return fmt.Sprintf("%s %s",
		paint(fmt.Sprintf("%-8s", state), os.Stdout, color),
		paint(filename, os.Stdout, ansiCyan))
}
