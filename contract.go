package izengo

import (
	"fmt"
	"regexp"
	"unicode/utf8"
)

// ContractField declares one accepted parameter.
type ContractField struct {
	Name     string
	Type     string
	Required bool
	Default  any
	// HasDefault distinguishes an explicit nil default from none. When false
	// and Default != nil, Default is still applied.
	HasDefault bool
	Format     *regexp.Regexp
	In         []any
	Min        *int
	Max        *int
	Validate   func(value any) bool
}

// ContractErrors maps field names to validation messages.
type ContractErrors map[string][]string

// Add appends a message for key.
func (e ContractErrors) Add(key, message string) {
	e[key] = append(e[key], message)
}

// Any reports whether there are any errors.
func (e ContractErrors) Any() bool { return len(e) > 0 }

// Empty reports whether there are no errors.
func (e ContractErrors) Empty() bool { return len(e) == 0 }

// ToMap returns a copy of the error map.
func (e ContractErrors) ToMap() map[string][]string {
	out := make(map[string][]string, len(e))
	for k, v := range e {
		cp := make([]string, len(v))
		copy(cp, v)
		out[k] = cp
	}
	return out
}

// FullMessages flattens errors into "key message" strings.
func (e ContractErrors) FullMessages() []string {
	var out []string
	for key, messages := range e {
		for _, message := range messages {
			out = append(out, key+" "+message)
		}
	}
	return out
}

// ContractResult is the outcome of Contract.Call.
type ContractResult struct {
	Values map[string]any
	Errors ContractErrors
}

// Success reports whether validation passed.
func (r ContractResult) Success() bool { return r.Errors.Empty() }

// Failure reports whether validation failed.
func (r ContractResult) Failure() bool { return !r.Success() }

// Get returns a coerced value by key.
func (r ContractResult) Get(key string) any { return r.Values[key] }

// ErrorMessages returns full error messages.
func (r ContractResult) ErrorMessages() []string { return r.Errors.FullMessages() }

// Contract is a dependency-free params validator base.
type Contract struct {
	Fields []ContractField
	// Rules run after field validation; they may inspect Values and call
	// AddError.
	Rules []func(c *Contract)

	values map[string]any
	errors ContractErrors
}

// NewContract returns an empty Contract.
func NewContract(fields ...ContractField) *Contract {
	return &Contract{Fields: fields}
}

// Values returns the validated values of the current call.
func (c *Contract) Values() map[string]any { return c.values }

// Errors returns the current errors.
func (c *Contract) Errors() ContractErrors { return c.errors }

// AddError records a custom validation error (used inside Rules).
func (c *Contract) AddError(key, message string) {
	c.errors.Add(key, message)
}

// Call validates params, coercing accepted fields and applying defaults.
func (c *Contract) Call(params map[string]any) ContractResult {
	c.values = make(map[string]any)
	c.errors = make(ContractErrors)
	normalized := make(map[string]any, len(params))
	for k, v := range params {
		normalized[k] = v
	}

	for _, field := range c.Fields {
		raw := normalized[field.Name]
		if blankValue(raw) {
			if field.Required {
				c.errors.Add(field.Name, "wajib diisi")
			} else if field.HasDefault || field.Default != nil {
				c.values[field.Name] = field.Default
			} else {
				c.values[field.Name] = nil
			}
			continue
		}
		value, err := Coerce(raw, field.Type)
		if err != nil {
			c.errors.Add(field.Name, "tidak valid")
			continue
		}
		before := len(c.errors[field.Name])
		c.validateOptions(field, value)
		if len(c.errors[field.Name]) == before {
			c.values[field.Name] = value
		}
	}
	for _, rule := range c.Rules {
		if rule != nil {
			rule(c)
		}
	}
	return ContractResult{Values: c.values, Errors: c.errors}
}

func (c *Contract) validateOptions(field ContractField, value any) {
	if field.Format != nil && !field.Format.MatchString(fmt.Sprint(value)) {
		c.errors.Add(field.Name, "tidak valid")
	}
	if len(field.In) > 0 {
		found := false
		for _, allowed := range field.In {
			if equalValues(value, allowed) {
				found = true
				break
			}
		}
		if !found {
			c.errors.Add(field.Name, "tidak termasuk dalam daftar")
		}
	}
	if field.Min != nil {
		if length, ok := valueLength(value); ok && length < *field.Min {
			c.errors.Add(field.Name, fmt.Sprintf("terlalu pendek (minimal %d karakter)", *field.Min))
		}
	}
	if field.Max != nil {
		if length, ok := valueLength(value); ok && length > *field.Max {
			c.errors.Add(field.Name, fmt.Sprintf("terlalu panjang (maksimal %d karakter)", *field.Max))
		}
	}
	if field.Validate != nil && !field.Validate(value) {
		c.errors.Add(field.Name, "tidak valid")
	}
}

func blankValue(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case []string:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}

func valueLength(value any) (int, bool) {
	switch v := value.(type) {
	case string:
		return utf8.RuneCountInString(v), true
	case []any:
		return len(v), true
	case []string:
		return len(v), true
	case map[string]any:
		return len(v), true
	}
	return 0, false
}
