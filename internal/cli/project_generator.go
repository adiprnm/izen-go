package cli

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"
)

// ProjectData is the template data for a new project.
type ProjectData struct {
	Name        string
	Title       string
	Module      string
	ReplaceLine string
}

// ProjectGenerator scaffolds a new Go project.
type ProjectGenerator struct {
	Name  string
	Title string
	Force bool
	Tests bool
	Root  string // CLI root (where NAME is resolved)
}

// NewProjectGenerator validates name and prepares paths.
func NewProjectGenerator(name string, force, tests bool, root string) (*ProjectGenerator, error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("project name is required")
	}
	target := name
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return nil, err
	}
	base := filepath.Base(abs)
	parts := strings.FieldsFunc(base, func(r rune) bool { return r == '-' || r == '_' })
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return &ProjectGenerator{
		Name:  base,
		Title: strings.Join(parts, " "),
		Force: force,
		Tests: tests,
		Root:  abs,
	}, nil
}

func (g *ProjectGenerator) moduleName() string {
	return strings.ReplaceAll(g.Name, " ", "-")
}

func (g *ProjectGenerator) replaceLine() string {
	candidate := os.Getenv("IZEN_GO_LOCAL_PATH")
	if candidate == "" {
		candidate = filepath.Join(filepath.Dir(g.Root), "izen-go")
	}
	if info, err := os.Stat(filepath.Join(candidate, "go.mod")); err != nil || info.IsDir() {
		return ""
	}
	rel, err := filepath.Rel(g.Root, candidate)
	if err != nil {
		return ""
	}
	rel = filepath.ToSlash(rel)
	if !strings.HasPrefix(rel, ".") {
		rel = "./" + rel
	}
	return "replace github.com/adiprnm/izen-go => " + rel
}

// Call writes the project files.
func (g *ProjectGenerator) Call() error {
	if info, err := os.Stat(g.Root); err == nil && info.IsDir() {
		entries, _ := os.ReadDir(g.Root)
		if len(entries) > 0 && !g.Force {
			return fmt.Errorf("%s already exists and is not empty (use --force to scaffold into it)", g.Name)
		}
	}
	for _, dir := range []string{"app", "migrations", "storage", "storage/uploads"} {
		path := filepath.Join(g.Root, dir)
		if err := os.MkdirAll(path, 0o755); err != nil {
			return err
		}
		gitkeep := filepath.Join(path, ".gitkeep")
		if _, err := os.Stat(gitkeep); os.IsNotExist(err) {
			if err := os.WriteFile(gitkeep, []byte{}, 0o644); err != nil {
				return err
			}
		}
	}

	data := ProjectData{
		Name:        g.Name,
		Title:       g.Title,
		Module:      g.moduleName(),
		ReplaceLine: g.replaceLine(),
	}
	type entry struct{ path, tmpl string }
	entries := []entry{
		{"go.mod", "templates/project/gomod.tmpl"},
		{"main.go", "templates/project/main.go.tmpl"},
		{"config/database.yaml", "templates/project/database.yaml.tmpl"},
		{"config/storage.yml", "templates/project/storage.yml.tmpl"},
		{"migrations/000001_create_rate_limits.up.sql", "templates/project/create_rate_limits.up.sql.tmpl"},
		{"migrations/000001_create_rate_limits.down.sql", "templates/project/create_rate_limits.down.sql.tmpl"},
		{"app/layout.html", "templates/project/layout.html.tmpl"},
		{"Dockerfile", "templates/project/Dockerfile.tmpl"},
		{".dockerignore", "templates/project/dockerignore.tmpl"},
		{".gitignore", "templates/project/gitignore.tmpl"},
		{".env.example", "templates/project/env.example.tmpl"},
		{"README.md", "templates/project/README.md.tmpl"},
		{"AGENTS.md", "templates/project/AGENTS.md.tmpl"},
	}
	if g.Tests {
		entries = append(entries, entry{"main_test.go", "templates/project/main_test.go.tmpl"})
	}
	for _, e := range entries {
		content, err := renderTemplate(e.tmpl, data)
		if err != nil {
			return err
		}
		if err := g.write(e.path, content); err != nil {
			return err
		}
	}
	if err := g.write("config/deploy.yml", kamalDeployYml(g.Name)); err != nil {
		return err
	}
	if err := g.write(".kamal/secrets-common", kamalSecrets()); err != nil {
		return err
	}
	g.summary()
	return nil
}

func (g *ProjectGenerator) write(rel, content string) error {
	path := filepath.Join(g.Root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw := []byte(content)
	if strings.HasSuffix(rel, ".go") {
		if formatted, err := format.Source(raw); err == nil {
			raw = formatted
		}
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, Created(filepath.Join(g.Name, rel)))
	return nil
}

func (g *ProjectGenerator) summary() {
	fmt.Fprintln(os.Stdout)
	fmt.Fprintf(os.Stdout, "%s created in %s.\n", Heading("Project "+g.Title), Path(g.Name))
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, Heading("Next steps:"))
	fmt.Fprintf(os.Stdout, "  %s\n", Step("cd "+g.Name))
	fmt.Fprintf(os.Stdout, "  %s\n", Step("go mod tidy"))
	fmt.Fprintf(os.Stdout, "  %s\n", Step("izen migration migrate"))
	fmt.Fprintf(os.Stdout, "  %s\n", Step("izen dev"))
	fmt.Fprintln(os.Stdout)
	fmt.Fprintf(os.Stdout, "Kamal deploy config written to %s with secrets in %s.\n",
		Path("config/deploy.yml"), Path(".kamal/secrets-common"))
}
