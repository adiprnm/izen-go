package izengo

import (
	"strings"
	"unicode"
)

// SlugGenerate turns text into a URL-friendly slug, falling back to "item" when
// no usable characters remain.
func SlugGenerate(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == ' ', r == '_', r == '-':
			if r == '_' {
				b.WriteRune('-')
			} else {
				b.WriteRune(r)
			}
		}
	}
	// Collapse whitespace and dashes into single dashes, trim edges.
	parts := strings.FieldsFunc(b.String(), func(r rune) bool {
		return unicode.IsSpace(r) || r == '-'
	})
	slug := strings.Join(parts, "-")
	if slug == "" {
		return "item"
	}
	return slug
}

// SlugUnique returns a slug derived from text that does not collide with taken,
// ignoring ignore (a slug already owned by the edited record).
func SlugUnique(text string, taken []string, ignore string) string {
	base := SlugGenerate(text)
	used := make(map[string]struct{}, len(taken))
	for _, t := range taken {
		if t != ignore {
			used[t] = struct{}{}
		}
	}
	candidate := base
	suffix := 2
	for {
		if _, exists := used[candidate]; !exists {
			return candidate
		}
		candidate = base + "-" + itoa(suffix)
		suffix++
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
