package config

type Config struct {
	DiscordToken           string `env:"DISCORD_TOKEN,required"`
	MaxTiktokUrlPerMessage int    `env:"MAX_TIKTOK_URL_PER_MESSAGE" envDefault:"3"`
	BoostedServerWebhook
}

type BoostedServerWebhook struct {
	ID    string `env:"BOOSTED_SERVER_WEBHOOK_ID"`
	Token string `env:"BOOSTED_SERVER_WEBHOOK_TOKEN"`
}
