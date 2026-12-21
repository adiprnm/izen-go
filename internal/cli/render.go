package cli

import (
	"embed"
	"fmt"
	"path/filepath"
	"text/template"
)

//go:embed templates/project/* templates/module/*
var templateFS embed.FS

func renderTemplate(name string, data any) (string, error) {
	tmpl, err := template.New(filepath.Base(name)).Delims("<%", "%>").ParseFS(templateFS, name)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf stringsBuilder
	if err := tmpl.ExecuteTemplate(&buf, filepath.Base(name), data); err != nil {
		return "", fmt.Errorf("render template %s: %w", name, err)
	}
	return buf.String(), nil
}

type stringsBuilder struct {
	data []byte
}

func (b *stringsBuilder) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *stringsBuilder) String() string { return string(b.data) }
