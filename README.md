# ✨ Aether

> *"Drop a link. I'll bring the post back."*

A Discord traveler who brings TikToks, Reels, Shorts, and tweets back to your chat.

> [!NOTE]
> Aether is an unofficial fan project. It is not affiliated with, endorsed by, or sponsored by HoYoverse or Genshin Impact.
> Genshin Impact and its characters belong to their respective owners.

## What he brings back

| Link | How | What you get |
| --- | --- | --- |
| TikTok | Send the link, or `/download tiktok` | Videos and slideshows |
| Instagram | Send the link | Reels, photos, and carousels |
| YouTube Shorts | `/download ytshorts` | The video |
| X / Twitter | Send the link | A reply with a working embed through [FxTwitter](https://github.com/FxEmbed/FxEmbed) |

- The original embed is hidden once the reply is there.
- Posts with more than 10 files get page buttons. Only the person who shared the link can turn pages or delete the reply.
- `/ping` tells you if he's around.

Add these next to a TikTok or Instagram link:

| Flag | Effect |
| --- | --- |
| `--spoiler` | Hides the media behind a spoiler |
| `--audio` | Adds the soundtrack of a TikTok slideshow |

## Inviting him

1. Create an application in the [Discord Developer Portal](https://discord.com/developers/applications).
2. Under **Bot**, enable the **Message Content** intent, which he needs to see links.
3. Invite it with the `bot` and `applications.commands` scopes and these permissions:
   - View Channels, Send Messages, Read Message History, Embed Links, Attach Files
   - Manage Messages, to hide the original embeds (optional)

## Running

### Docker

The image contains everything except Redis. Put your token into `.env`:

```sh
DISCORD_TOKEN=your-token
```

Then save this as `compose.yml` and run `docker compose up -d --build`:

```yaml
services:
  aether:
    build: .
    restart: unless-stopped
    env_file: .env
    environment:
      REDIS_ADDR: redis:6379
    depends_on:
      - redis

  redis:
    image: redis:8-alpine
    restart: unless-stopped
```

### From source

You need Go 1.27, Redis, [yt-dlp](https://github.com/yt-dlp/yt-dlp), ffmpeg, and a [JavaScript runtime for yt-dlp](https://github.com/yt-dlp/yt-dlp/wiki/EJS).

```sh
go run .
```

## Configuration

Set these as environment variables or in `.env`.

| Variable | Default | Description |
| --- | --- | --- |
| `DISCORD_TOKEN` | *required* | Bot token |
| `MAX_TIKTOK_URL_PER_MESSAGE` | `3` | TikTok links handled per message |
| `MAX_INSTAGRAM_URL_PER_MESSAGE` | `3` | Instagram links handled per message |
| `YTDLP_PATH` | `yt-dlp` | Path to the yt-dlp executable |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `REDIS_USERNAME` | | Redis username |
| `REDIS_PASSWORD` | | Redis password |
| `REDIS_DB` | `0` | Redis database |
| `BOOSTED_SERVER_WEBHOOK_ID` | | Webhook in a level 3 boosted server, which hosts files that are too large for the server they were requested in |
| `BOOSTED_SERVER_WEBHOOK_TOKEN` | | Token of that webhook |

## When he comes back empty-handed

- **Downloads suddenly fail:** sites change often. Raise `YTDLP_VERSION` in the [Dockerfile](Dockerfile) to the latest [yt-dlp release](https://github.com/yt-dlp/yt-dlp/releases) and rebuild.
- **Slideshows fail, but TikTok videos work:** slideshows depend on [tikwm.com](https://www.tikwm.com), which may be down.
- **Private posts:** he can only reach what is visible without an account.

Please only download what you have the right to share.

## Privacy and terms

Aether doesn't store your messages. The [privacy policy](PRIVACY.md) explains what happens with links, and the [terms of service](TERMS.md) apply when you use the bot.

## License

[AGPL-3.0](LICENSE)
