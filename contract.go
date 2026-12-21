package izengo

// Errors maps field names to validation messages.
type Errors map[string]string

// Valid reports whether there are no validation errors.
func (e Errors) Valid() bool { return len(e) == 0 }

// Rule validates a single field value and returns an error message, or "".
type Rule func(value any) string

// Contract is a dependency-free params validator base.
type Contract struct {
	Errors Errors
}

// NewContract returns an empty Contract.
func NewContract() *Contract {
	return &Contract{Errors: make(Errors)}
}

// Validate runs rules against values and records any field errors.
func (c *Contract) Validate(values map[string]any, rules map[string]Rule) Errors {
	c.Errors = make(Errors)
	for field, rule := range rules {
		if msg := rule(values[field]); msg != "" {
			c.Errors[field] = msg
		}
	}
	return c.Errors
}
