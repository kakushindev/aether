package config

type Config struct {
	DiscordToken              string `env:"DISCORD_TOKEN,required"`
	MaxTiktokUrlPerMessage    int    `env:"MAX_TIKTOK_URL_PER_MESSAGE" envDefault:"3"`
	MaxInstagramUrlPerMessage int    `env:"MAX_INSTAGRAM_URL_PER_MESSAGE" envDefault:"3"`
	YtDlpPath                 string `env:"YTDLP_PATH" envDefault:"yt-dlp"`
	BoostedServerWebhook
	RedisConfig
}

type BoostedServerWebhook struct {
	ID    string `env:"BOOSTED_SERVER_WEBHOOK_ID"`
	Token string `env:"BOOSTED_SERVER_WEBHOOK_TOKEN"`
}

type RedisConfig struct {
	Addr     string `env:"REDIS_ADDR" envDefault:"localhost:6379"`
	Password string `env:"REDIS_PASSWORD" envDefault:""`
	DB       int    `env:"REDIS_DB" envDefault:"0"`
	Username string `env:"REDIS_USERNAME" envDefault:""`
}
