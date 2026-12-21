package izengo

import (
	"regexp"
	"strings"
)

// Sanitizer allow-lists (exported so an app can extend them at boot).
var (
	SanitizerAllowedTags = []string{
		"p", "br", "strong", "b", "em", "i", "u", "s", "del", "ins", "mark", "blockquote",
		"ul", "ol", "li", "h1", "h2", "h3", "h4", "h5", "h6", "a", "code", "pre", "span", "hr",
	}
	SanitizerAllowedAttrs  = []string{"href", "title"}
	SanitizerVoidTags      = []string{"br", "hr"}
	SanitizerDroppedBlocks = []string{"script", "style", "iframe", "object", "embed", "form", "textarea", "button", "svg"}
	SanitizerSafeSchemes   = []string{"http://", "https://", "mailto:"}
)

var (
	sanitizerCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	sanitizerTagRe     = regexp.MustCompile(`</?\s*([a-zA-Z][a-zA-Z0-9]*)((?:[^>"']|"[^"]*"|'[^']*')*)>`)
	sanitizerAttrRe    = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	sanitizerSchemeRe  = regexp.MustCompile(`\A[a-z][a-z0-9+.-]*:`)
	sanitizerSpaceRe   = regexp.MustCompile(`[\x00-\x20]+`)
)

func inStringList(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// Sanitize keeps a conservative allow-list of rich-text HTML tags/attributes
// and drops scripts, event handlers and javascript: URLs.
func Sanitize(html string) string {
	if html == "" {
		return ""
	}
	text := sanitizerCommentRe.ReplaceAllString(html, "")
	for _, tag := range SanitizerDroppedBlocks {
		block := regexp.MustCompile("(?is)<" + regexp.QuoteMeta(tag) + `\b.*?</` + regexp.QuoteMeta(tag) + `\s*>`)
		text = block.ReplaceAllString(text, "")
		open := regexp.MustCompile("(?is)<" + regexp.QuoteMeta(tag) + `\b[^>]*/?>`)
		text = open.ReplaceAllString(text, "")
	}
	return sanitizerTagRe.ReplaceAllStringFunc(text, func(match string) string {
		parts := sanitizerTagRe.FindStringSubmatch(match)
		tag := strings.ToLower(parts[1])
		attrs := parts[2]
		closing := strings.HasPrefix(match, "</")
		if !inStringList(SanitizerAllowedTags, tag) {
			return ""
		}
		if closing {
			if inStringList(SanitizerVoidTags, tag) {
				return ""
			}
			return "</" + tag + ">"
		}
		if inStringList(SanitizerVoidTags, tag) {
			return "<" + tag + ">"
		}
		return "<" + tag + cleanAttributes(attrs) + ">"
	})
}

func cleanAttributes(attrs string) string {
	var b strings.Builder
	for _, m := range sanitizerAttrRe.FindAllStringSubmatch(attrs, -1) {
		name := strings.ToLower(m[1])
		if !inStringList(SanitizerAllowedAttrs, name) {
			continue
		}
		value := m[2]
		if value == "" && m[3] != "" {
			value = m[3]
		}
		if value == "" && m[4] != "" {
			value = m[4]
		}
		value = strings.TrimSpace(value)
		if name == "href" && unsafeURL(value) {
			continue
		}
		b.WriteString(" " + name + "=\"" + escapeHTMLAttr(value) + "\"")
	}
	return b.String()
}

func unsafeURL(value string) bool {
	normalized := strings.ToLower(sanitizerSpaceRe.ReplaceAllString(value, ""))
	if strings.HasPrefix(normalized, "/") || strings.HasPrefix(normalized, "#") {
		return false
	}
	for _, scheme := range SanitizerSafeSchemes {
		if strings.HasPrefix(normalized, scheme) {
			return false
		}
	}
	return sanitizerSchemeRe.MatchString(normalized)
}

func escapeHTMLAttr(value string) string {
	value = strings.ReplaceAll(value, "&", "&amp;")
	value = strings.ReplaceAll(value, `"`, "&quot;")
	value = strings.ReplaceAll(value, "<", "&lt;")
	value = strings.ReplaceAll(value, ">", "&gt;")
	return value
}
