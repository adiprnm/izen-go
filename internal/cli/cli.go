package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	izengo "github.com/adiprnm/izen-go"
)

const defaultDevPort = "3000"

// Run dispatches a CLI invocation and returns the exit code.
func Run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stdout, usage())
		return 0
	}
	group := args[0]
	rest := args[1:]

	var err error
	switch group {
	case "migration", "db":
		action := ""
		if len(rest) > 0 {
			action = rest[0]
			rest = rest[1:]
		}
		err = runMigration(action, rest)
	case "module", "modules":
		action := ""
		if len(rest) > 0 {
			action = rest[0]
			rest = rest[1:]
		}
		err = runModule(action, rest)
	case "native", "spinel", "build":
		err = runNative(rest)
	case "dev", "server", "serve":
		err = runDev(rest)
	case "new", "init":
		err = runProjectNew(rest)
	case "version", "-v", "--version":
		fmt.Fprintf(os.Stdout, "izen-go %s\n", izengo.Version)
	case "-h", "--help", "help":
		fmt.Fprintln(os.Stdout, usage())
	default:
		err = fmt.Errorf("unknown command group: %s (run with --help)", group)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, ErrorText(err.Error()))
		return 1
	}
	return 0
}

func runMigration(action string, argv []string) error {
	switch action {
	case "generate", "g":
		if len(argv) == 0 || argv[0] == "" {
			return errors.New("migration name is required")
		}
		name := argv[0]
		_, err := WriteMigration(izengo.Root(), name,
			"-- up migration: "+name+"\n",
			"-- down migration: "+name+"\n")
		return err
	case "migrate", "m":
		migrated, err := izengo.Migrate()
		if err != nil {
			return err
		}
		if len(migrated) == 0 {
			fmt.Fprintln(os.Stdout, Nothing("nothing to migrate"))
			return nil
		}
		for _, file := range migrated {
			fmt.Fprintln(os.Stdout, Migrated(file))
		}
		return nil
	case "rollback", "r":
		step := 1
		if len(argv) > 0 {
			if n, err := strconv.Atoi(argv[0]); err == nil && n > 0 {
				step = n
			}
		}
		rolled, err := izengo.Rollback(step)
		if err != nil {
			return err
		}
		if len(rolled) == 0 {
			fmt.Fprintln(os.Stdout, Nothing("nothing to rollback"))
			return nil
		}
		for _, file := range rolled {
			fmt.Fprintln(os.Stdout, RolledBack(file))
		}
		return nil
	case "status", "s":
		entries, err := izengo.MigrationStatus()
		if err != nil {
			return err
		}
		for _, entry := range entries {
			fmt.Fprintln(os.Stdout, MigrationStatusLine(entry.State, entry.File))
		}
		return nil
	case "", "-h", "--help":
		fmt.Fprintln(os.Stdout, usage())
		return nil
	default:
		return fmt.Errorf("unknown migration command: %s (run with --help)", action)
	}
}

// WriteMigration writes a migration pair under root/migrations and prints
// created lines. It returns the version.
func WriteMigration(root, name, upSQL, downSQL string) (int64, error) {
	prev := izengo.Root()
	if root != "" {
		izengo.SetRoot(root)
	}
	version, paths, err := izengo.WriteMigration(name, upSQL, downSQL)
	izengo.SetRoot(prev)
	if err != nil {
		return version, err
	}
	prefix := root
	for _, p := range paths {
		rel := p
		if prefix != "" {
			if r, err := filepath.Rel(prefix, p); err == nil {
				rel = r
			}
		}
		fmt.Fprintln(os.Stdout, Created(rel))
	}
	return version, nil
}

func runModule(action string, argv []string) error {
	switch action {
	case "new", "scaffold", "generate", "g":
		return moduleNew(argv)
	case "", "-h", "--help":
		fmt.Fprintln(os.Stdout, usage())
		return nil
	default:
		return fmt.Errorf("unknown module command: %s (run with --help)", action)
	}
}

func moduleNew(argv []string) error {
	if len(argv) == 0 || argv[0] == "" {
		return errors.New("module name is required")
	}
	name := argv[0]
	opts := ModuleOptions{Tests: true, Views: true, Migration: true, Routes: true}
	var pairs [][2]string
	for _, arg := range argv[1:] {
		switch arg {
		case "--no-test":
			opts.Tests = false
		case "--no-views":
			opts.Views = false
		case "--no-migration":
			opts.Migration = false
		case "--no-routes":
			opts.Routes = false
		case "--force":
			opts.Force = true
		default:
			if strings.HasPrefix(arg, "--") {
				return fmt.Errorf("unknown option: %s", arg)
			}
			fieldName := arg
			fieldType := "string"
			if idx := strings.Index(arg, ":"); idx >= 0 {
				fieldName = arg[:idx]
				fieldType = arg[idx+1:]
			}
			pairs = append(pairs, [2]string{fieldName, fieldType})
		}
	}
	gen, err := NewModuleGenerator(name, pairs, opts, izengo.Root())
	if err != nil {
		return err
	}
	return gen.Call()
}

func runProjectNew(argv []string) error {
	if len(argv) == 0 || argv[0] == "-h" || argv[0] == "--help" {
		fmt.Fprintln(os.Stdout, usage())
		return nil
	}
	force, tests := false, true
	name := ""
	for _, arg := range argv {
		switch arg {
		case "--force":
			force = true
		case "--no-test":
			tests = false
		default:
			if strings.HasPrefix(arg, "--") {
				return fmt.Errorf("unknown option: %s", arg)
			}
			if name != "" {
				return fmt.Errorf("unexpected argument: %s", arg)
			}
			name = arg
		}
	}
	root, err := os.Getwd()
	if err != nil {
		root = izengo.Root()
	}
	gen, err := NewProjectGenerator(name, force, tests, root)
	if err != nil {
		return err
	}
	return gen.Call()
}

func runDev(argv []string) error {
	port := envOr("PORT", defaultDevPort)
	host := os.Getenv("HOST")
	config := "config.ru"
	appEnv := ""
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		next := func() string {
			if i+1 < len(argv) {
				i++
				return argv[i]
			}
			return ""
		}
		switch arg {
		case "-p", "--port":
			port = next()
		case "-o", "--host", "--bind":
			host = next()
		case "-c", "--config":
			config = next()
		case "-e", "--env":
			appEnv = next()
		case "-h", "--help":
			fmt.Fprintln(os.Stdout, devUsage())
			return nil
		default:
			if strings.HasPrefix(arg, "-") {
				return fmt.Errorf("unknown option: %s", arg)
			}
			return fmt.Errorf("unexpected argument: %s", arg)
		}
	}
	root := izengo.Root()
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return errors.New("no go.mod found — run `izen new` or create one")
	}
	pkg := "."
	if config != "" && config != "config.ru" && config != "main.go" {
		pkg = config
	}
	command := []string{"go", "run", pkg, "--port", port}
	if host != "" {
		command = append(command, "--host", host)
	}
	if appEnv != "" {
		command = append(command, "--env", appEnv)
	}
	fmt.Fprintln(os.Stdout, Dim("$ "+strings.Join(command, " ")))
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("dev server exited with status %d", exitErr.ExitCode())
		}
		return errors.New("could not start the dev server — is `go` installed and on PATH?")
	}
	return nil
}

func runNative(argv []string) error {
	action := ""
	if len(argv) > 0 {
		action = argv[0]
		argv = argv[1:]
	}
	root := izengo.Root()
	switch action {
	case "build":
		outName := filepath.Base(root)
		cmd := exec.Command("go", "build", "-o", outName, ".")
		cmd.Dir = root
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go build failed: %w", err)
		}
		fmt.Fprintln(os.Stdout, Built(relativeToRoot(root, filepath.Join(root, outName))))
		return nil
	case "run", "serve":
		args := append([]string{"run", "."}, argv...)
		cmd := exec.Command("go", args...)
		cmd.Dir = root
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go run failed: %w", err)
		}
		return nil
	case "clean":
		outName := filepath.Base(root)
		path := filepath.Join(root, outName)
		_ = os.Remove(path)
		fmt.Fprintln(os.Stdout, Removed(relativeToRoot(root, path)))
		return nil
	case "deploy":
		return runKamal(append([]string{"deploy"}, argv...))
	case "kamal":
		return runKamal(argv)
	case "generate", "pack":
		fmt.Fprintln(os.Stdout, Dim("Go builds natively; there is no lowering step. Use `izen native build`."))
		return nil
	case "", "-h", "--help":
		fmt.Fprintln(os.Stdout, nativeUsage())
		return nil
	default:
		return fmt.Errorf("unknown native command: %s (run with --help)", action)
	}
}

func runKamal(argv []string) error {
	config := "config/deploy.yml"
	if _, err := os.Stat(filepath.Join(izengo.Root(), config)); err != nil {
		return fmt.Errorf("no %s found — run `izen new` first", config)
	}
	command := []string{"kamal"}
	if len(argv) == 0 {
		command = append(command, "-c", config)
	} else {
		command = append(command, argv[0], "-c", config)
		command = append(command, argv[1:]...)
	}
	fmt.Fprintln(os.Stdout, Dim("$ "+strings.Join(command, " ")))
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = izengo.Root()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("could not run `kamal` — is it installed and on PATH? (%v)", err)
	}
	return nil
}

func relativeToRoot(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return rel
	}
	return path
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func helpGap(name string, width int) string {
	n := width - len(name)
	if n < 2 {
		n = 2
	}
	return strings.Repeat(" ", n)
}

func helpEntry(name, description string) string {
	return "  " + Command(name) + helpGap(name, 34) + description
}

func helpFlag(name, description string) string {
	return "  " + Flag(name) + helpGap(name, 34) + description
}

func devUsage() string {
	return strings.Join([]string{
		Heading("Usage:") + " " + Command("izen dev") + " [options]",
		"",
		"Boot the Go development server (go run .).",
		"",
		Heading("Options:"),
		helpFlag("-p, --port PORT", "port to bind (default: 3000)"),
		helpFlag("-o, --host HOST", "host/interface to bind"),
		helpFlag("-c, --config PATH", "package/main path to run (default: .)"),
		helpFlag("-e, --env ENV", "APP_ENV to run under (default: development)"),
		"",
		Heading("Environment:"),
		helpFlag("PORT", "same as --port"),
		helpFlag("HOST", "same as --host"),
		"",
		Heading("Examples:"),
		"  " + Command("izen dev"),
		"  " + Command("izen dev --port 3000 --host 0.0.0.0"),
	}, "\n")
}

func nativeUsage() string {
	return strings.Join([]string{
		Heading("Usage:") + " " + Command("izen build") + " [options]",
		"",
		"Build or run this Go app. Go produces a native binary directly, so",
		"there is no lowering/pack step.",
		"",
		Heading("Commands:"),
		helpEntry("native build", "build the binary with go build"),
		helpEntry("native run", "boot the app with go run"),
		helpEntry("native clean", "remove the built binary"),
		helpEntry("native deploy [ARGS]", "deploy with Kamal (config/deploy.yml)"),
		helpEntry("native kamal ARGS", "run any Kamal command"),
	}, "\n")
}

func usage() string {
	return strings.Join([]string{
		Heading("Usage:") + " " + Command("izen") + " <group> <command> [args]",
		"",
		Heading("New project:"),
		helpEntry("new NAME", "scaffold a new project in ./NAME"),
		"",
		Heading("Development:"),
		helpEntry("dev", "boot the development server (go run)"),
		"",
		Heading("Migration:"),
		helpEntry("migration generate NAME", "create an empty up/down migration pair"),
		helpEntry("migration migrate", "run all pending up migrations"),
		helpEntry("migration rollback [STEP]", "roll back the last STEP migrations (default 1)"),
		helpEntry("migration status", "show applied and pending migrations"),
		"",
		Heading("Module:"),
		helpEntry("module new NAME", "scaffold a domain module (NAME is singular)"),
		helpEntry("[field:type ...]", "fields to generate (see field types below)"),
		"",
		Heading("Native:"),
		helpEntry("native build", "build the binary with go build"),
		helpEntry("native run", "boot the app with go run"),
		helpEntry("native clean", "remove the built binary"),
		helpEntry("native deploy", "deploy with Kamal"),
		helpEntry("native kamal ARGS", "run any Kamal command"),
		"",
		Heading("New options:"),
		helpFlag("--no-test", "skip test files"),
		helpFlag("--force", "scaffold into a non-empty directory"),
		"",
		Heading("Module options:"),
		helpFlag("--no-test", "skip test files"),
		helpFlag("--no-views", "skip view templates"),
		helpFlag("--no-migration", "skip the migration pair"),
		helpFlag("--no-routes", "skip adding routes to main.go"),
		helpFlag("--force", "overwrite an existing module directory"),
		"",
		Heading("Field types:"),
		"  string (default), text, integer, float, boolean, date, datetime, time",
		"",
		Heading("Examples:"),
		"  " + Command("izen new blog"),
		"  " + Command("izen dev --port 3000"),
		"  " + Command("izen migration generate create_users"),
		"  " + Command("izen migration migrate"),
		"  " + Command("izen migration rollback 2"),
		"  " + Command("izen module new post title:string body:text"),
		"",
		Heading("Environment:") + " APP_ENV=" + Path(izengo.DBEnv()),
	}, "\n")
}
