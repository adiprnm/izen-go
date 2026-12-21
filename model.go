package izengo

import (
	"fmt"
	"sort"
	"strings"
)

// Attribute describes one Model attribute.
type Attribute struct {
	Name     string
	Type     string
	Required bool
	Default  any
}

// Model is a tiny attribute-based value object. It describes and holds domain
// attributes and does not know about persistence or validation.
type Model struct {
	attrs  []Attribute
	values map[string]any
}

// NewModel builds a Model from options. With strict=false (pass false as the
// last argument) values are neither coerced nor required.
func NewModel(attrs []Attribute, values map[string]any, strict ...bool) (*Model, error) {
	isStrict := true
	if len(strict) > 0 {
		isStrict = strict[0]
	}
	normalized := make(map[string]any, len(values))
	for k, v := range values {
		normalized[k] = v
	}
	m := &Model{attrs: attrs, values: make(map[string]any, len(attrs))}
	for _, attr := range attrs {
		raw, exists := normalized[attr.Name]
		if !exists {
			if attr.Default != nil {
				m.values[attr.Name] = attr.Default
				continue
			}
			if attr.Required && isStrict {
				return nil, fmt.Errorf("missing required attribute :%s for model", attr.Name)
			}
			m.values[attr.Name] = nil
			continue
		}
		if raw == nil || !isStrict || attr.Type == "" || normalizeTypeName(attr.Type) == TypeAny {
			m.values[attr.Name] = raw
			continue
		}
		coerced, err := Coerce(raw, attr.Type)
		if err != nil {
			return nil, err
		}
		m.values[attr.Name] = coerced
	}
	return m, nil
}

// Get returns an attribute value and whether the attribute exists.
func (m *Model) Get(key string) (any, bool) {
	v, ok := m.values[key]
	return v, ok
}

// MustGet returns the value or nil.
func (m *Model) MustGet(key string) any {
	return m.values[key]
}

// GetString returns a string attribute or "".
func (m *Model) GetString(key string) string {
	if v, ok := m.values[key]; ok && v != nil {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprint(v)
	}
	return ""
}

// Set assigns an attribute value.
func (m *Model) Set(key string, value any) {
	m.values[key] = value
}

// Attributes returns the declared attribute specs.
func (m *Model) Attributes() []Attribute { return m.attrs }

// ToMap returns a shallow copy of all attributes.
func (m *Model) ToMap() map[string]any {
	out := make(map[string]any, len(m.values))
	for k, v := range m.values {
		out[k] = v
	}
	return out
}

// Equal reports whether m and other hold the same attributes.
func (m *Model) Equal(other *Model) bool {
	if m == nil || other == nil || len(m.values) != len(other.values) {
		return false
	}
	for k, v := range m.values {
		ov, ok := other.values[k]
		if !ok || !equalValues(v, ov) {
			return false
		}
	}
	return true
}

// String renders a compact inspect form.
func (m *Model) String() string {
	keys := make([]string, 0, len(m.values))
	for k := range m.values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, m.values[k]))
	}
	return "#<Model " + strings.Join(parts, " ") + ">"
}

func equalValues(a, b any) bool {
	if af, ok := numericFloat(a); ok {
		if bf, ok2 := numericFloat(b); ok2 {
			return af == bf
		}
	}
	return fmt.Sprintf("%#v", a) == fmt.Sprintf("%#v", b)
}

func numericFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case float64:
		return n, true
	case float32:
		return float64(n), true
	}
	return 0, false
}
