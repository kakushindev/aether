package utils

import (
	"regexp"
	"strings"
)

var (
	markdownToken = regexp.MustCompile("https?://\\S+|[\\\\*_~|`<\\[\\]]")
	markdownLine  = regexp.MustCompile(`(?m)^(\s*)(#{1,3} |-# |>|[-+] |\d+\. )`)
)

// EscapeMarkdown makes Discord show text literally while keeping URLs clickable.
func EscapeMarkdown(text string) string {
	text = markdownToken.ReplaceAllStringFunc(text, func(token string) string {
		if len(token) > 1 {
			return token
		}
		return `\` + token
	})
	return markdownLine.ReplaceAllStringFunc(text, func(prefix string) string {
		marker := strings.TrimLeft(prefix, " \t\r\n")
		indent := prefix[:len(prefix)-len(marker)]
		if dot := strings.IndexByte(marker, '.'); dot > 0 {
			return indent + marker[:dot] + `\` + marker[dot:]
		}
		return indent + `\` + marker
	})
}
