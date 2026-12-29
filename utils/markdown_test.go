package utils

import "testing"

func TestEscapeMarkdown(t *testing.T) {
	tests := map[string]string{
		"**bold** _it_ ||x||":            `\*\*bold\*\* \_it\_ \|\|x\|\|`,
		"see https://a.b/c_d_e *now*":    `see https://a.b/c_d_e \*now\*`,
		"#fyp # x":                       "#fyp # x",
		"# title\n- item\n1. one\n> q":   "\\# title\n\\- item\n1\\. one\n\\> q",
		"[a](https://b.c) <@123> `x`":    "\\[a\\](https://b.c) \\<@123> \\`x\\`",
		`back\slash`:                     `back\\slash`,
		"Scramble up ur name & I’ll 😍❤️": "Scramble up ur name & I’ll 😍❤️",
	}
	for text, want := range tests {
		if got := EscapeMarkdown(text); got != want {
			t.Errorf("EscapeMarkdown(%q) = %q, want %q", text, got, want)
		}
	}
}
