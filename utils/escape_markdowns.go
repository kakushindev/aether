package utils

import (
	"github.com/dlclark/regexp2"
	"strings"
)

type EscapeMarkdownOptions struct {
	Bold              bool
	BulletedList      bool
	CodeBlock         bool
	CodeBlockContent  bool
	Escape            bool
	Heading           bool
	InlineCode        bool
	InlineCodeContent bool
	Italic            bool
	MaskedLink        bool
	NumberedList      bool
	Spoiler           bool
	Strikethrough     bool
	Underline         bool
}

func EscapeMarkdown(text string, options EscapeMarkdownOptions) string {
	if !options.CodeBlockContent {
		return escapeMarkdownCodeBlockContent(text, options)
	}

	if !options.InlineCodeContent {
		return escapeMarkdownInlineCodeContent(text, options)
	}

	res := text
	if options.Escape {
		res = escapeEscape(res)
	}
	if options.InlineCode {
		res = escapeInlineCode(res)
	}
	if options.CodeBlock {
		res = escapeCodeBlock(res)
	}
	if options.Italic {
		res = escapeItalic(res)
	}
	if options.Bold {
		res = escapeBold(res)
	}
	if options.Underline {
		res = escapeUnderline(res)
	}
	if options.Strikethrough {
		res = escapeStrikethrough(res)
	}
	if options.Spoiler {
		res = escapeSpoiler(res)
	}
	if options.Heading {
		res = escapeHeading(res)
	}
	if options.BulletedList {
		res = escapeBulletedList(res)
	}
	if options.NumberedList {
		res = escapeNumberedList(res)
	}
	if options.MaskedLink {
		res = escapeMaskedLink(res)
	}
	return res
}

func escapeMarkdownCodeBlockContent(text string, options EscapeMarkdownOptions) string {
	splitText := strings.Split(text, "```")
	for i := 1; i < len(splitText); i += 2 {
		splitText[i] = EscapeMarkdown(splitText[i], options)
	}
	return strings.Join(splitText, "\\`\\`\\`")
}

func escapeMarkdownInlineCodeContent(text string, options EscapeMarkdownOptions) string {
	re := regexp2.MustCompile("(?<=^|[^`])``?(?=[^`]|$)", 0)
	res, _ := re.ReplaceFunc(text, func(match regexp2.Match) string {
		return strings.ReplaceAll(match.String(), "`", "\\`")
	}, -1, -1)

	return res
}

func escapeCodeBlock(text string) string {
	return strings.ReplaceAll(text, "```", "\\`\\`\\`")
}

func escapeInlineCode(text string) string {
	re := regexp2.MustCompile("(^|[^`])``?(?=[^`]|$)", 0)
	res, _ := re.ReplaceFunc(text, func(match regexp2.Match) string {
		return strings.ReplaceAll(match.String(), "`", "\\`")
	}, -1, -1)

	return res
}

func escapeItalic(text string) string {
	idx := 0
	newText, _ := regexp2.MustCompile(`(^|[^*])\*([^*]|\*\*|$)`, 0).ReplaceFunc(text, func(match regexp2.Match) string {
		if len(match.String()) == 2 {
			return match.String()
		}
		if match.String() == "**" {
			idx++
			if idx%2 == 1 {
				return `\\*` + match.String()
			}
			return match.String() + `\\*`
		}
		return `\\*` + match.String()
	}, -1, -1)
	idx = 0
	res, _ := regexp2.MustCompile(`(?<=^|[^_])(?<!<a?:.+|https?:\/\/\S+)_(?!:\d+>)([^_]|__|$)`, 0).ReplaceFunc(newText, func(match regexp2.Match) string {
		if len(match.String()) == 2 {
			return match.String()
		}
		if match.String() == "__" {
			idx++
			if idx%2 == 1 {
				return `\\_` + match.String()
			}
			return match.String() + `\\_`
		}
		return `\\_` + match.String()
	}, -1, -1)

	return res
}

func escapeBold(text string) string {
	idx := 0
	res, _ := regexp2.MustCompile(`\*\*(\*)?`, 0).ReplaceFunc(text, func(match regexp2.Match) string {
		if match.String() != "" {
			idx++
			if idx%2 == 1 {
				return match.String() + `\\*\\*`
			}
			return `\\*\\*` + match.String()
		}
		return `\\*\\*`
	}, -1, -1)

	return res
}

func escapeUnderline(text string) string {
	idx := 0
	res, _ := regexp2.MustCompile(`(?<!<a?:.+|https?:\/\/\S+)__(_)?(?!:\d+>)`, 0).ReplaceFunc(text, func(match regexp2.Match) string {
		if match.String() != "" {
			idx++
			if idx%2 == 1 {
				return match.String() + `\\_\\_`
			}
			return `\\_\\_` + match.String()
		}
		return `\\_\\_`
	}, -1, -1)
	return res
}

func escapeStrikethrough(text string) string {
	return strings.ReplaceAll(text, "~~", "\\~\\~")
}

func escapeSpoiler(text string) string {
	return strings.ReplaceAll(text, "||", "\\|\\|")
}

func escapeEscape(text string) string {
	return strings.ReplaceAll(text, "\\", "\\\\")
}

func escapeHeading(text string) string {
	res, _ := regexp2.MustCompile(`^( {0,2})([*-] )?( *)(#{1,3} )`, 0).Replace(text, "$1$2$3\\$4", -1, -1)
	return res
}

func escapeBulletedList(text string) string {
	res, _ := regexp2.MustCompile(`^( *)([*-])( +)`, 0).Replace(text, "$1\\$2$3", -1, -1)
	return res
}

func escapeNumberedList(text string) string {
	res, _ := regexp2.MustCompile(`^( *\d+)\.`, 0).Replace(text, "$1\\.", -1, -1)
	return res
}

func escapeMaskedLink(text string) string {
	res, _ := regexp2.MustCompile(`\[.+]\(.+\)`, 0).Replace(text, "\\$&", -1, -1)
	return res
}
