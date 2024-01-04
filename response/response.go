package response

import (
	"github.com/disgoorg/disgo/discord"
)

const (
	ColorInfo        = 0x3e9f85
	ColorError       = 0xc75a5a
	ColorSuccess     = 0x99db4d
	ColorWarning     = 0xe8dcbf
	ColorDiscordDark = 0x2b2d31
)

const (
	EmojiInfo    = "ℹ️"
	EmojiError   = "❌"
	EmojiSuccess = "✅"
	EmojiWarning = "⚠️"
)

func CreateEmbed(color int, desc *string, emoji *bool) *discord.EmbedBuilder {
	embed := discord.NewEmbedBuilder().
		SetColor(color)

	if desc != nil {
		embed.SetDescription(*desc)
	}

	if emoji != nil && desc != nil && *desc != "" {
		if *emoji {
			switch color {
			case ColorInfo:
				embed.SetDescriptionf("%s **|** %s", EmojiInfo, *desc)
				break
			case ColorError:
				embed.SetDescriptionf("%s **|** %s", EmojiError, *desc)
				break
			case ColorSuccess:
				embed.SetDescriptionf("%s **|** %s", EmojiSuccess, *desc)
				break
			case ColorWarning:
				embed.SetDescriptionf("%s **|** %s", EmojiWarning, *desc)
				break
			}
		}
	}

	return embed
}
