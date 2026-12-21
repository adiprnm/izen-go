package izengo

// Model is a tiny attribute-based value object. It describes and holds
// domain attributes and does not know about persistence or validation.
type Model struct {
	values map[string]any
}

// NewModel builds a Model from a copy of values.
func NewModel(values map[string]any) *Model {
	m := &Model{values: make(map[string]any, len(values))}
	for k, v := range values {
		m.values[k] = v
	}
	return m
}

// Get returns an attribute value and whether it is set.
func (m *Model) Get(key string) (any, bool) {
	v, ok := m.values[key]
	return v, ok
}

// Set assigns an attribute value.
func (m *Model) Set(key string, value any) {
	m.values[key] = value
}

// ToMap returns a shallow copy of all attributes.
func (m *Model) ToMap() map[string]any {
	out := make(map[string]any, len(m.values))
	for k, v := range m.values {
		out[k] = v
	}
	return out
}
