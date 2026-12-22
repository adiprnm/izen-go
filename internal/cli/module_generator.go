package cli

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var (
	moduleNameCamelRe   = regexp.MustCompile(`([a-z\d])([A-Z])`)
	snakeNameRe         = regexp.MustCompile(`\A[a-z][a-z0-9_]*\z`)
	reservedFieldNames  = map[string]bool{"id": true, "created_at": true, "updated_at": true}
	supportedFieldTypes = map[string]bool{
		"string": true, "text": true, "integer": true, "float": true,
		"boolean": true, "date": true, "datetime": true, "time": true,
	}
)

// ModuleOptions controls what `module new` generates.
type ModuleOptions struct {
	Tests     bool
	Views     bool
	Migration bool
	Routes    bool
	Force     bool
}

// ModuleField is one generated field with precomputed template fragments.
type ModuleField struct {
	Name                 string
	GoName               string
	Type                 string
	GoType               string
	SQLType              string
	Required             bool
	SampleParam          string
	ModelValueLiteral    string
	ApplyLine            string
	BindExpr             string
	RowAssignLine        string
	ContractFieldLiteral string
	FormInput            string
	Humanized            string
	SQLNamePad           string
}

// ModuleData is template data for a domain module.
type ModuleData struct {
	Name               string
	Package            string
	Namespace          string
	ModulePath         string
	Plural             string
	Fields             []ModuleField
	Primary            ModuleField
	FirstRequired      *ModuleField
	HasTimeField       bool
	PrimaryIsZero      string
	ValidParamsLiteral string
	ModelValuesLiteral string
	FieldNamesCSV      string
	PlaceholdersCSV    string
	BindExprsCSV       string
	BindArgsExprsCSV   string
	UpdateSetSQL       string
}

// ModuleGenerator scaffolds a domain module.
type ModuleGenerator struct {
	Name      string
	Plural    string
	Namespace string
	Package   string
	Fields    []ModuleField
	Options   ModuleOptions
	Root      string
}

var goTypeByFieldType = map[string]string{
	"string": "string", "text": "string", "integer": "int64", "float": "float64",
	"boolean": "bool", "date": "string", "datetime": "*time.Time", "time": "*time.Time",
}

var sqlTypeByFieldType = map[string]string{
	"string": "TEXT NOT NULL", "text": "TEXT NOT NULL DEFAULT ''",
	"integer": "INTEGER NOT NULL", "float": "REAL NOT NULL",
	"boolean": "INTEGER NOT NULL DEFAULT 0", "date": "TEXT NOT NULL",
	"datetime": "TEXT NOT NULL", "time": "TEXT NOT NULL",
}

// NewModuleGenerator validates name/fields and prepares template data.
func NewModuleGenerator(name string, fieldPairs [][2]string, opts ModuleOptions, root string) (*ModuleGenerator, error) {
	normalized, err := normalizeModuleName(name)
	if err != nil {
		return nil, err
	}
	fields, err := buildModuleFields(fieldPairs)
	if err != nil {
		return nil, err
	}
	return &ModuleGenerator{
		Name:      normalized,
		Plural:    Pluralize(normalized),
		Namespace: camelize(normalized),
		Package:   normalized,
		Fields:    fields,
		Options:   opts,
		Root:      root,
	}, nil
}

func normalizeModuleName(name string) (string, error) {
	normalized := moduleNameCamelRe.ReplaceAllString(name, "${1}_${2}")
	normalized = strings.ToLower(strings.ReplaceAll(normalized, "-", "_"))
	if !snakeNameRe.MatchString(normalized) {
		return "", fmt.Errorf("invalid module name %q (use snake_case, e.g. blog_post)", name)
	}
	singular := Singularize(normalized)
	if singular != normalized {
		return "", fmt.Errorf("module name %q looks plural; use the singular %q (the table and routes become %q)",
			normalized, singular, Pluralize(singular))
	}
	return normalized, nil
}

func normalizeFieldName(name string) (string, error) {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), "-", "_"))
	if !snakeNameRe.MatchString(normalized) {
		return "", fmt.Errorf("invalid field name %q", name)
	}
	if reservedFieldNames[normalized] {
		return "", fmt.Errorf("field name %q is reserved", normalized)
	}
	return normalized, nil
}

func camelize(name string) string {
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part == "" {
			continue
		}
		runes := []rune(part)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	return b.String()
}

func humanize(name string) string {
	parts := strings.Split(strings.ReplaceAll(name, "_", " "), " ")
	if len(parts) > 0 && parts[0] != "" {
		parts[0] = strings.ToUpper(parts[0][:1]) + parts[0][1:]
	}
	return strings.Join(parts, " ")
}

func buildModuleFields(pairs [][2]string) ([]ModuleField, error) {
	if len(pairs) == 0 {
		pairs = [][2]string{{"name", "string"}, {"description", "text"}}
	}
	fields := make([]ModuleField, 0, len(pairs))
	for _, pair := range pairs {
		name, err := normalizeFieldName(pair[0])
		if err != nil {
			return nil, err
		}
		kind := strings.ToLower(strings.TrimSpace(pair[1]))
		if kind == "" {
			kind = "string"
		}
		if !supportedFieldTypes[kind] {
			return nil, fmt.Errorf("unsupported field type %q for :%s (supported: string, text, integer, float, boolean, date, datetime, time)", kind, name)
		}
		goName := camelize(name)
		required := kind != "text" && kind != "boolean"
		sample := "sample"
		modelValue := `"sample"`
		switch kind {
		case "text":
			sample = "sample text"
			modelValue = `"sample text"`
		case "integer":
			sample = "1"
			modelValue = "int64(1)"
		case "float":
			sample = "1.5"
			modelValue = "1.5"
		case "boolean":
			sample = "true"
			modelValue = "true"
		case "date":
			sample = "2026-01-02 03:04:05"
			modelValue = `"2026-01-02"`
		case "datetime", "time":
			sample = "2026-01-02 03:04:05"
			modelValue = "time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)"
		}
		applyLine := ""
		switch kind {
		case "string", "text", "date":
			applyLine = fmt.Sprintf("if v, ok := values[%q].(string); ok { m.%s = v }", name, goName)
		case "integer":
			applyLine = fmt.Sprintf("if v, ok := values[%q].(int64); ok { m.%s = v }", name, goName)
		case "float":
			applyLine = fmt.Sprintf("if v, ok := values[%q].(float64); ok { m.%s = v }", name, goName)
		case "boolean":
			applyLine = fmt.Sprintf("if v, ok := values[%q].(bool); ok { m.%s = v }", name, goName)
		case "datetime", "time":
			applyLine = fmt.Sprintf("if v, ok := values[%q].(time.Time); ok { m.%s = &v }", name, goName)
		}
		bindExpr := "m." + goName
		switch kind {
		case "boolean":
			bindExpr = "izengo.BoolInt(m." + goName + ")"
		case "datetime", "time":
			bindExpr = "izengo.TimeValue(m." + goName + ")"
		}
		rowAssign := ""
		switch kind {
		case "string", "text", "date":
			rowAssign = fmt.Sprintf("m.%s = izengo.StringAttribute(row, %q)", goName, name)
		case "integer":
			rowAssign = fmt.Sprintf("m.%s = izengo.IntAttribute(row, %q)", goName, name)
		case "float":
			rowAssign = fmt.Sprintf("m.%s = izengo.FloatAttribute(row, %q)", goName, name)
		case "boolean":
			rowAssign = fmt.Sprintf("m.%s = izengo.BoolAttribute(row, %q)", goName, name)
		case "datetime", "time":
			rowAssign = fmt.Sprintf("m.%s = izengo.TimeAttribute(row, %q)", goName, name)
		}
		contractLit := fmt.Sprintf("izengo.ContractField{Name: %q, Type: %q, Required: %v", name, kind, required)
		if !required {
			contractLit += ", HasDefault: true, Default: "
			if kind == "boolean" {
				contractLit += "false"
			} else {
				contractLit += `""`
			}
		}
		contractLit += "}"

		formInput := ""
		switch kind {
		case "text":
			formInput = fmt.Sprintf(`<textarea name="%s">{{.item.%s}}</textarea>`, name, goName)
		case "boolean":
			formInput = fmt.Sprintf(`<input type="checkbox" name="%s" value="1"{{if .item.%s}} checked{{end}}>`, name, goName)
		case "integer":
			formInput = fmt.Sprintf(`<input type="number" name="%s" value="{{.item.%s}}">`, name, goName)
		case "float":
			formInput = fmt.Sprintf(`<input type="number" step="any" name="%s" value="{{.item.%s}}">`, name, goName)
		case "date":
			formInput = fmt.Sprintf(`<input type="date" name="%s" value="{{.item.%s}}">`, name, goName)
		case "datetime", "time":
			formInput = fmt.Sprintf(`<input type="text" name="%s" value="{{if .item.%s}}{{.item.%s}}{{end}}">`, name, goName, goName)
		default:
			formInput = fmt.Sprintf(`<input type="text" name="%s" value="{{.item.%s}}">`, name, goName)
		}

		fields = append(fields, ModuleField{
			Name:                 name,
			GoName:               goName,
			Type:                 kind,
			GoType:               goTypeByFieldType[kind],
			SQLType:              sqlTypeByFieldType[kind],
			Required:             required,
			SampleParam:          sample,
			ModelValueLiteral:    modelValue,
			ApplyLine:            applyLine,
			BindExpr:             bindExpr,
			RowAssignLine:        rowAssign,
			ContractFieldLiteral: contractLit,
			FormInput:            formInput,
			Humanized:            humanize(name),
			SQLNamePad:           fmt.Sprintf("%-11s", name),
		})
	}
	return fields, nil
}

func (g *ModuleGenerator) templateData() ModuleData {
	modulePath := strings.TrimSpace(g.readModulePath())
	validPairs := make([]string, 0, len(g.Fields))
	modelPairs := make([]string, 0, len(g.Fields))
	names := make([]string, 0, len(g.Fields))
	placeholders := make([]string, 0, len(g.Fields))
	binds := make([]string, 0, len(g.Fields))
	updates := make([]string, 0, len(g.Fields))
	hasTime := false
	for _, f := range g.Fields {
		validPairs = append(validPairs, fmt.Sprintf("%q: %q", f.Name, f.SampleParam))
		modelPairs = append(modelPairs, fmt.Sprintf("%q: %s", f.Name, f.ModelValueLiteral))
		names = append(names, f.Name)
		placeholders = append(placeholders, "?")
		binds = append(binds, f.BindExpr)
		updates = append(updates, f.Name+" = ?")
		if f.Type == "datetime" || f.Type == "time" {
			hasTime = true
		}
	}
	data := ModuleData{
		Name:               g.Name,
		Package:            g.Package,
		Namespace:          g.Namespace,
		ModulePath:         modulePath,
		Plural:             g.Plural,
		Fields:             g.Fields,
		Primary:            g.Fields[0],
		HasTimeField:       hasTime,
		ValidParamsLiteral: "map[string]any{" + strings.Join(validPairs, ", ") + "}",
		ModelValuesLiteral: "map[string]any{" + strings.Join(modelPairs, ", ") + "}",
		FieldNamesCSV:      strings.Join(names, ", "),
		PlaceholdersCSV:    strings.Join(placeholders, ", "),
		BindExprsCSV:       strings.Join(binds, ", "),
		BindArgsExprsCSV:   strings.Join(binds, ", "),
		UpdateSetSQL:       strings.Join(updates, ", "),
	}
	for i := range g.Fields {
		if g.Fields[i].Required {
			f := g.Fields[i]
			data.FirstRequired = &f
			break
		}
	}
	p := g.Fields[0]
	switch p.Type {
	case "string", "date":
		data.PrimaryIsZero = "item." + p.GoName + ` == ""`
	case "integer", "float":
		data.PrimaryIsZero = "item." + p.GoName + " == 0"
	case "boolean":
		data.PrimaryIsZero = "!item." + p.GoName
	case "datetime", "time":
		data.PrimaryIsZero = "item." + p.GoName + " == nil"
	}
	return data
}

func (g *ModuleGenerator) readModulePath() string {
	raw, err := os.ReadFile(filepath.Join(g.Root, "go.mod"))
	if err != nil {
		return g.Name
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return g.Name
}

// Call scaffolds the module files, migration, routes and tests.
func (g *ModuleGenerator) Call() error {
	dir := filepath.Join(g.Root, "internal", g.Name)
	if info, err := os.Stat(dir); err == nil && info.IsDir() && !g.Options.Force {
		return fmt.Errorf("internal/%s already exists (use --force to overwrite)", g.Name)
	}
	data := g.templateData()
	write := func(rel, tmpl string) error {
		content, err := renderTemplate(tmpl, data)
		if err != nil {
			return err
		}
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
		outln(Created(rel))
		return nil
	}

	appFiles := []struct{ rel, tmpl string }{
		{filepath.Join("internal", g.Name, "model.go"), "templates/module/model.go.tmpl"},
		{filepath.Join("internal", g.Name, "contract.go"), "templates/module/contract.go.tmpl"},
		{filepath.Join("internal", g.Name, "repository.go"), "templates/module/repository.go.tmpl"},
		{filepath.Join("internal", g.Name, "controller.go"), "templates/module/controller.go.tmpl"},
	}
	for _, f := range appFiles {
		if err := write(f.rel, f.tmpl); err != nil {
			return err
		}
	}
	if g.Options.Tests {
		testFiles := []struct{ rel, tmpl string }{
			{filepath.Join("internal", g.Name, "model_test.go"), "templates/module/model_test.go.tmpl"},
			{filepath.Join("internal", g.Name, "contract_test.go"), "templates/module/contract_test.go.tmpl"},
			{filepath.Join("internal", g.Name, "repository_test.go"), "templates/module/repository_test.go.tmpl"},
			{filepath.Join("internal", g.Name, "controller_test.go"), "templates/module/controller_test.go.tmpl"},
		}
		for _, f := range testFiles {
			if err := write(f.rel, f.tmpl); err != nil {
				return err
			}
		}
	}
	if g.Options.Views {
		views := []struct{ rel, tmpl string }{
			{filepath.Join("internal", g.Name, "index.html"), "templates/module/index.html.tmpl"},
			{filepath.Join("internal", g.Name, "show.html"), "templates/module/show.html.tmpl"},
			{filepath.Join("internal", g.Name, "new.html"), "templates/module/new.html.tmpl"},
			{filepath.Join("internal", g.Name, "edit.html"), "templates/module/edit.html.tmpl"},
		}
		for _, f := range views {
			if err := write(f.rel, f.tmpl); err != nil {
				return err
			}
		}
	}
	if g.Options.Migration {
		up, err := renderTemplate("templates/module/migration_up.sql.tmpl", data)
		if err != nil {
			return err
		}
		down, err := renderTemplate("templates/module/migration_down.sql.tmpl", data)
		if err != nil {
			return err
		}
		if _, err := WriteMigration(g.Root, "create_"+g.Plural, up, down); err != nil {
			return err
		}
	}
	if g.Options.Routes {
		if err := g.addRoutes(data); err != nil {
			return err
		}
	}
	g.summary()
	return nil
}

func (g *ModuleGenerator) addRoutes(data ModuleData) error {
	path := filepath.Join(g.Root, "internal", "app", "app.go")
	raw, err := os.ReadFile(path)
	if err != nil {
		outln(WarningText("could not find internal/app/app.go; add the module routes manually:"))
		outln(g.routesSnippet(data))
		return nil
	}
	source := string(raw)
	if strings.Contains(source, `GET /`+g.Plural+`"`) {
		outln(Skipped(fmt.Sprintf("routes (/%s already registered in internal/app/app.go)", g.Plural)))
		return nil
	}
	importLine := fmt.Sprintf("\t%s \"%s/internal/%s\"\n", g.Name, data.ModulePath, g.Name)
	if !strings.Contains(source, "internal/"+g.Name+`"`) {
		if !strings.Contains(source, "// cli:module-imports") {
			return fmt.Errorf("could not find // cli:module-imports in internal/app/app.go; add the import for %s manually", g.Name)
		}
		source = insertBeforeLineMarker(source, "// cli:module-imports", importLine)
	}
	snippet := g.routesSnippet(data) + "\n\n"
	if !strings.Contains(source, "// cli:module-routes") {
		return fmt.Errorf("could not find // cli:module-routes in internal/app/app.go; add these routes manually:\n%s", g.routesSnippet(data))
	}
	source = insertBeforeLineMarker(source, "// cli:module-routes", snippet)
	raw = []byte(source)
	if formatted, err := format.Source(raw); err == nil {
		raw = formatted
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return err
	}
	outln(Updated(fmt.Sprintf("internal/app/app.go (added /%s routes)", g.Plural)))
	return nil
}

func (g *ModuleGenerator) routesSnippet(data ModuleData) string {
	content, err := renderTemplate("templates/module/routes.tmpl", data)
	if err != nil {
		return ""
	}
	return strings.TrimRight(content, "\n")
}

func insertBeforeLineMarker(source, marker, insertion string) string {
	idx := strings.Index(source, marker)
	if idx < 0 {
		return source
	}
	lineStart := strings.LastIndex(source[:idx], "\n")
	if lineStart < 0 {
		lineStart = 0
	} else {
		lineStart++
	}
	return source[:lineStart] + insertion + source[lineStart:]
}

func (g *ModuleGenerator) summary() {
	outln()
	outf("%s scaffolded in %s.\n", Heading("Module "+g.Namespace), Path("internal/"+g.Name))
	if g.Options.Migration {
		outf("Run %s to create the %s table.\n", Step("izen migration migrate"), Path(g.Plural))
	}
}
