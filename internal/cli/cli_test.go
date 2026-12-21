package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInflector(t *testing.T) {
	plurals := map[string]string{
		"post": "posts", "category": "categories", "box": "boxes",
		"blog_post": "blog_posts", "person": "people", "data": "data",
		"status": "statuses",
	}
	for word, want := range plurals {
		if got := Pluralize(word); got != want {
			t.Fatalf("Pluralize(%q) = %q, want %q", word, got, want)
		}
	}
	singulars := map[string]string{
		"posts": "post", "categories": "category", "boxes": "box",
		"blog_posts": "blog_post", "people": "person", "status": "status",
		"analysis": "analysis", "bus": "bus", "news": "news", "custom": "custom",
	}
	for word, want := range singulars {
		if got := Singularize(word); got != want {
			t.Fatalf("Singularize(%q) = %q, want %q", word, got, want)
		}
	}
}

func TestStyleColorModes(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("NO_COLOR", "")
	if got := Created("file.txt"); !strings.Contains(got, "\x1b[") {
		t.Fatalf("expected ANSI escapes: %q", got)
	}
	t.Setenv("NO_COLOR", "1")
	if got := Created("file.txt"); strings.Contains(got, "\x1b[") {
		t.Fatalf("NO_COLOR should disable escapes: %q", got)
	}
}

func TestProjectGeneratorScaffolds(t *testing.T) {
	frameworkRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("IZEN_GO_LOCAL_PATH", frameworkRoot)
	root := t.TempDir()
	gen, err := NewProjectGenerator("blog", false, true, root)
	if err != nil {
		t.Fatal(err)
	}
	if gen.Title != "Blog" || gen.Name != "blog" {
		t.Fatalf("gen = %#v", gen)
	}
	if err := gen.Call(); err != nil {
		t.Fatal(err)
	}
	expected := []string{
		"go.mod", "cmd/blog/main.go", "internal/app/app.go", "internal/app/app_test.go",
		"internal/layout.html", "config/database.yaml", "config/storage.yml",
		"migrations/000001_create_rate_limits.up.sql",
		"migrations/000001_create_rate_limits.down.sql",
		"Dockerfile", ".dockerignore", ".gitignore", ".env.example",
		"README.md", "AGENTS.md", "storage/uploads/.gitkeep",
	}
	for _, rel := range expected {
		if _, err := os.Stat(filepath.Join(root, "blog", rel)); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}
	goMod, _ := os.ReadFile(filepath.Join(root, "blog", "go.mod"))
	if !strings.Contains(string(goMod), "module blog") || !strings.Contains(string(goMod), "replace github.com/adiprnm/izen-go =>") {
		t.Fatalf("go.mod = %s", goMod)
	}
	mainGo, _ := os.ReadFile(filepath.Join(root, "blog", "cmd", "blog", "main.go"))
	if !strings.Contains(string(mainGo), `app "blog/internal/app"`) {
		t.Fatalf("cmd/blog/main.go = %s", mainGo)
	}
	appGo, _ := os.ReadFile(filepath.Join(root, "blog", "internal", "app", "app.go"))
	if !strings.Contains(string(appGo), "// cli:module-imports") ||
		!strings.Contains(string(appGo), "// cli:module-routes") ||
		!strings.Contains(string(appGo), "Hello from Blog.") {
		t.Fatalf("internal/app/app.go = %s", appGo)
	}

	if _, err := NewProjectGenerator("blog", false, true, root); err != nil {
		t.Fatal(err)
	}
	if gen2, _ := NewProjectGenerator("blog", false, true, root); gen2.Call() == nil {
		t.Fatal("expected non-empty directory error without force")
	}
	forceGen, _ := NewProjectGenerator("blog", true, false, root)
	if err := forceGen.Call(); err != nil {
		t.Fatal(err)
	}
	// --no-test still writes a fresh project without test files.
	noTestRoot := t.TempDir()
	noTest, _ := NewProjectGenerator("plain", false, false, noTestRoot)
	if err := noTest.Call(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(noTestRoot, "plain", "internal", "app", "app_test.go")); !os.IsNotExist(err) {
		t.Fatalf("--no-test should skip app_test.go: %v", err)
	}
}

func TestModuleGeneratorScaffoldsAndValidates(t *testing.T) {
	frameworkRoot, _ := filepath.Abs(filepath.Join("..", ".."))
	t.Setenv("IZEN_GO_LOCAL_PATH", frameworkRoot)
	root := t.TempDir()
	project, _ := NewProjectGenerator("blog", false, true, root)
	if err := project.Call(); err != nil {
		t.Fatal(err)
	}
	projectRoot := filepath.Join(root, "blog")
	opts := ModuleOptions{Tests: true, Views: true, Migration: true, Routes: true}
	gen, err := NewModuleGenerator("blog_post", [][2]string{
		{"title", "string"}, {"body", "text"}, {"price", "integer"},
		{"active", "boolean"}, {"published_at", "datetime"}, {"due", "date"},
	}, opts, projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := gen.Call(); err != nil {
		t.Fatal(err)
	}
	expected := []string{
		"internal/blog_post/model.go", "internal/blog_post/contract.go", "internal/blog_post/repository.go",
		"internal/blog_post/controller.go", "internal/blog_post/model_test.go", "internal/blog_post/contract_test.go",
		"internal/blog_post/repository_test.go", "internal/blog_post/controller_test.go",
		"internal/blog_post/index.html", "internal/blog_post/show.html", "internal/blog_post/new.html", "internal/blog_post/edit.html",
		"migrations/000002_create_blog_posts.up.sql", "migrations/000002_create_blog_posts.down.sql",
	}
	for _, rel := range expected {
		if _, err := os.Stat(filepath.Join(projectRoot, rel)); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}
	appGo, _ := os.ReadFile(filepath.Join(projectRoot, "internal", "app", "app.go"))
	source := string(appGo)
	if !strings.Contains(source, `blog_post "blog/internal/blog_post"`) {
		t.Fatalf("missing module import:\n%s", source)
	}
	if !strings.Contains(source, `GET /blog_posts/{id}`) || !strings.Contains(source, `DELETE /blog_posts/{id}`) {
		t.Fatalf("missing routes:\n%s", source)
	}
	// Re-running skips duplicate routes.
	if err := gen.Call(); err == nil {
		t.Fatal("re-running module new without force should fail on existing directory")
	}

	// Default fields when none are given.
	genDefault, err := NewModuleGenerator("category", nil, opts, projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := genDefault.Call(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(projectRoot, "migrations", "000003_create_categories.up.sql")); err != nil {
		t.Fatalf("default module migration missing: %v", err)
	}

	if _, err := NewModuleGenerator("posts", nil, opts, projectRoot); err == nil || !strings.Contains(err.Error(), "looks plural") {
		t.Fatalf("expected plural error, got %v", err)
	}
	if _, err := NewModuleGenerator("post", [][2]string{{"id", "integer"}}, opts, projectRoot); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("expected reserved error, got %v", err)
	}
	if _, err := NewModuleGenerator("post", [][2]string{{"x", "blob"}}, opts, projectRoot); err == nil || !strings.Contains(err.Error(), "unsupported field type") {
		t.Fatalf("expected type error, got %v", err)
	}
	if _, err := NewModuleGenerator("bad-name", nil, opts, projectRoot); err != nil {
		t.Fatalf("hyphen should normalize: %v", err)
	}
}

func TestGeneratedProjectCompilesAndTests(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping generated project compile in short mode")
	}
	frameworkRoot, _ := filepath.Abs(filepath.Join("..", ".."))
	t.Setenv("IZEN_GO_LOCAL_PATH", frameworkRoot)
	root := t.TempDir()
	project, _ := NewProjectGenerator("blog", false, true, root)
	if err := project.Call(); err != nil {
		t.Fatal(err)
	}
	projectRoot := filepath.Join(root, "blog")
	opts := ModuleOptions{Tests: true, Views: true, Migration: true, Routes: true}
	gen, err := NewModuleGenerator("post", [][2]string{
		{"title", "string"}, {"body", "text"}, {"price", "integer"},
		{"active", "boolean"}, {"published_at", "datetime"},
	}, opts, projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := gen.Call(); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = projectRoot
		cmd.Env = os.Environ()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s failed: %v\n%s", name, strings.Join(args, " "), err, out)
		}
	}
	run("go", "mod", "tidy")
	run("go", "test", "./...")
}
