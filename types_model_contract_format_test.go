package izengo

import (
	"regexp"
	"testing"
	"time"
)

func TestCoerceTypes(t *testing.T) {
	if v, err := Coerce(42, TypeString); err != nil || v != "42" {
		t.Fatalf("string: %v %v", v, err)
	}
	if v, err := Coerce("42", TypeInteger); err != nil || v != int64(42) {
		t.Fatalf("integer: %v %v", v, err)
	}
	if v, err := Coerce("1.5", TypeFloat); err != nil || v != 1.5 {
		t.Fatalf("float: %v %v", v, err)
	}
	if v, err := Coerce("1", TypeBoolean); err != nil || v != true {
		t.Fatalf("bool 1: %v %v", v, err)
	}
	if v, err := Coerce("0", TypeBoolean); err != nil || v != false {
		t.Fatalf("bool 0: %v %v", v, err)
	}
	if _, err := Coerce("nope", TypeBoolean); err == nil {
		t.Fatal("expected boolean coercion error")
	}
	parsed, err := Coerce("2026-01-02 03:04:05", TypeTime)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if !parsed.(time.Time).Equal(want) || parsed.(time.Time).Location() != time.UTC {
		t.Fatalf("time = %v", parsed)
	}
	offset, err := Coerce("2026-01-02 03:04:05 +07:00", TypeTime)
	if err != nil {
		t.Fatal(err)
	}
	if offset.(time.Time).Format(time.RFC3339) != "2026-01-02T03:04:05+07:00" {
		t.Fatalf("offset = %v", offset)
	}
	rubyTime, err := Coerce("2026-12-17 00:00:00 UTC", TypeTime)
	if err != nil {
		t.Fatal(err)
	}
	if rubyTime.(time.Time).UTC().Format("2006-01-02 15:04:05") != "2026-12-17 00:00:00" {
		t.Fatalf("ruby utc time = %v", rubyTime)
	}
	row := map[string]any{"published_at": "2026-12-17 00:00:00 UTC"}
	if got := TimeAttribute(row, "published_at"); got == nil || got.UTC().Format("2006-01-02") != "2026-12-17" {
		t.Fatalf("TimeAttribute ruby utc = %v", got)
	}
	if TimeValue(nil) != nil {
		t.Fatal("TimeValue(nil) should be nil")
	}
	sv := "halo"
	if StringValue(nil) != nil || StringValue(&sv) != "halo" {
		t.Fatal("StringValue mismatch")
	}
	if !TypesValid("42", TypeInteger) || TypesValid("x", TypeInteger) {
		t.Fatal("TypesValid mismatch")
	}
}

func TestModelAttributes(t *testing.T) {
	attrs := []Attribute{
		{Name: "id", Type: TypeInteger, Required: false},
		{Name: "name", Type: TypeString, Required: true},
		{Name: "price", Type: TypeInteger, Required: false, Default: 0},
	}
	m, err := NewModel(attrs, map[string]any{"id": "1", "name": "Kopi", "price": "25000"})
	if err != nil {
		t.Fatal(err)
	}
	if m.MustGet("id") != int64(1) || m.GetString("name") != "Kopi" || m.MustGet("price") != int64(25000) {
		t.Fatalf("model = %#v", m.ToMap())
	}
	if _, err := NewModel(attrs, map[string]any{"name": "Teh"}); err != nil {
		t.Fatal(err)
	}
	if m2, _ := NewModel(attrs, map[string]any{"name": "Teh"}); m2.MustGet("price") != 0 {
		t.Fatalf("default price = %v", m2.MustGet("price"))
	}
	if _, err := NewModel(attrs, nil); err == nil {
		t.Fatal("expected missing required attribute error")
	}
	lenient, err := NewModel(attrs, map[string]any{"name": "Kopi", "price": "abc"}, false)
	if err != nil || lenient.MustGet("price") != "abc" {
		t.Fatalf("lenient = %v %v", lenient.MustGet("price"), err)
	}
	a, _ := NewModel(attrs, map[string]any{"name": "A"})
	b, _ := NewModel(attrs, map[string]any{"name": "A"})
	if !a.Equal(b) {
		t.Fatal("models should be equal")
	}
	if got := a.ToMap(); got["name"] != "A" || got["id"] != nil {
		t.Fatalf("to map = %#v", got)
	}
}

func TestContractValidation(t *testing.T) {
	min1, max120 := 1, 120
	contract := NewContract(
		ContractField{Name: "name", Type: TypeString, Required: true, Min: &min1, Max: &max120},
		ContractField{Name: "email", Type: TypeString, Required: false},
		ContractField{Name: "age", Type: TypeInteger, Required: false, HasDefault: true, Default: 0},
		ContractField{Name: "code", Type: TypeString, Required: false, Format: regexp.MustCompile(`^[a-z]+$`), In: []any{"abc", "xyz"}},
	)
	contract.Rules = append(contract.Rules, func(c *Contract) {
		if c.Values()["name"] == "admin" && blankValue(c.Values()["email"]) {
			c.AddError("email", "wajib diisi")
		}
	})
	result := contract.Call(map[string]any{"name": "Adi", "age": "30", "code": "abc"})
	if !result.Success() {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	if result.Get("name") != "Adi" || result.Get("age") != int64(30) {
		t.Fatalf("result = %#v", result.Values)
	}
	missing := contract.Call(map[string]any{})
	if missing.Success() || len(missing.Errors["name"]) == 0 || missing.Errors["name"][0] != "wajib diisi" {
		t.Fatalf("missing = %#v", missing.Errors)
	}
	invalid := contract.Call(map[string]any{"name": "admin", "code": "ABC"})
	if invalid.Success() {
		t.Fatal("expected custom rule failure")
	}
	if len(invalid.Errors["email"]) == 0 || invalid.Errors["email"][0] != "wajib diisi" {
		t.Fatalf("custom rule errors = %#v", invalid.Errors)
	}
	if len(invalid.Errors["code"]) == 0 {
		t.Fatalf("format errors = %#v", invalid.Errors)
	}
	tooLong := contract.Call(map[string]any{"name": "x", "age": "1", "code": "abc"})
	if !tooLong.Success() {
		t.Fatalf("unexpected: %v", tooLong.Errors)
	}
	notIn := contract.Call(map[string]any{"name": "x", "code": "def"})
	if len(notIn.Errors["code"]) == 0 {
		t.Fatalf("in errors = %#v", notIn.Errors)
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := FormatNumber(65000); got != "65.000" {
		t.Fatalf("number = %q", got)
	}
	if got := FormatNumber(-1500); got != "-1.500" {
		t.Fatalf("number neg = %q", got)
	}
	if got := FormatMoney(65000); got != "Rp65.000" {
		t.Fatalf("money = %q", got)
	}
	ts := time.Date(2026, 9, 25, 1, 21, 0, 0, time.UTC)
	if got := FormatDatetime(&ts); got != "25 Sep 2026 01:21" {
		t.Fatalf("datetime = %q", got)
	}
	later := ts.Add(2 * time.Hour)
	if got := FormatAge(&ts, later); got != "2h" {
		t.Fatalf("age = %q", got)
	}
	if got := FormatAge(nil); got != "" {
		t.Fatalf("age nil = %q", got)
	}
}
