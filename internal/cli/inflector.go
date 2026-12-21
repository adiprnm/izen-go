package cli

import (
	"regexp"
	"strings"
)

var (
	irregular = map[string]string{
		"person": "people",
		"child":  "children",
		"man":    "men",
		"woman":  "women",
		"tooth":  "teeth",
		"foot":   "feet",
		"mouse":  "mice",
		"goose":  "geese",
	}
	uncountable = map[string]bool{
		"data": true, "equipment": true, "information": true, "money": true,
		"news": true, "series": true, "species": true,
	}
	singularS = map[string]bool{
		"address": true, "alias": true, "analysis": true, "apparatus": true, "atlas": true,
		"axis": true, "basis": true, "bonus": true, "bus": true, "cactus": true, "campus": true,
		"canvas": true, "census": true, "chaos": true, "class": true, "cosmos": true, "crisis": true,
		"focus": true, "gas": true, "glass": true, "grass": true, "iris": true, "lens": true,
		"loss": true, "process": true, "status": true, "success": true, "thesis": true, "virus": true,
	}

	pluralEnding1  = regexp.MustCompile(`(s|x|z|ch|sh)\z`)
	pluralEnding2  = regexp.MustCompile(`[^aeiou]y\z`)
	pluralEndingFe = regexp.MustCompile(`fe\z`)
	pluralEndingF  = regexp.MustCompile(`f\z`)

	singularSS  = regexp.MustCompile(`ss\z`)
	singularIES = regexp.MustCompile(`ies\z`)
	singularES  = regexp.MustCompile(`(x|z|ch|sh)es\z`)
	singularVES = regexp.MustCompile(`ves\z`)
	singularSss = regexp.MustCompile(`s\z`)
)

// Pluralize returns the plural of the last snake_case segment.
func Pluralize(word string) string {
	if word == "" || uncountable[word] {
		return word
	}
	if idx := strings.LastIndex(word, "_"); idx >= 0 {
		return word[:idx+1] + Pluralize(word[idx+1:])
	}
	if irregular[word] != "" {
		return irregular[word]
	}
	switch {
	case pluralEnding1.MatchString(word):
		return word + "es"
	case pluralEnding2.MatchString(word):
		return word[:len(word)-1] + "ies"
	case pluralEndingFe.MatchString(word):
		return word[:len(word)-2] + "ves"
	case pluralEndingF.MatchString(word):
		return word[:len(word)-1] + "ves"
	default:
		return word + "s"
	}
}

// Singularize is a best-effort inverse of Pluralize.
func Singularize(word string) string {
	if word == "" || uncountable[word] || singularS[word] {
		return word
	}
	if idx := strings.LastIndex(word, "_"); idx >= 0 {
		return word[:idx+1] + Singularize(word[idx+1:])
	}
	for singular, plural := range irregular {
		if word == plural {
			return singular
		}
	}
	switch {
	case singularSS.MatchString(word):
		return word
	case singularIES.MatchString(word):
		return word[:len(word)-3] + "y"
	case singularES.MatchString(word):
		return word[:len(word)-2]
	case singularVES.MatchString(word):
		return word[:len(word)-3] + "f"
	case singularSss.MatchString(word):
		return word[:len(word)-1]
	default:
		return word
	}
}
