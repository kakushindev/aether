// Package delivery turns links into messages with the post's media attached.
package delivery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/kakushindev/aether/links"
	"github.com/kakushindev/aether/media"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/services"
)

const (
	// Timeout bounds the time from receiving a link to having its media.
	Timeout = 3 * time.Minute

	// maxFiles is Discord's limit for both attachments and gallery items.
	maxFiles = 10
	// parallelDownloads keeps carousels from starting ten yt-dlp processes at once.
	parallelDownloads = 3

	PageRoute   = "/post/{platform}/{id}/{page}/{author}/{options}/{button}"
	DeleteRoute = "/delete/{author}"
)

type Options struct {
	Spoiler bool
	Audio   bool
}

// ParseOptions reads the flags users put next to their link.
func ParseOptions(content string) Options {
	return Options{
		Spoiler: strings.Contains(content, "--spoiler"),
		Audio:   strings.Contains(content, "--audio"),
	}
}

func (o Options) encode() string {
	encoded := "-"
	if o.Spoiler {
		encoded += "s"
	}
	if o.Audio {
		encoded += "a"
	}
	return encoded
}

type Request struct {
	Link      links.Link
	Page      int
	Options   Options
	Requester snowflake.ID
	// Limit is the largest file the destination accepts.
	Limit int64
}

// ParsePage restores the request behind a page button.
func ParsePage(vars map[string]string) (Request, error) {
	page, err := strconv.Atoi(vars["page"])
	if err != nil {
		return Request{}, err
	}
	author, err := snowflake.Parse(vars["author"])
	if err != nil {
		return Request{}, err
	}
	return Request{
		Link:      links.ByID(links.Platform(vars["platform"]), vars["id"]),
		Page:      page,
		Options:   Options{Spoiler: strings.Contains(vars["options"], "s"), Audio: strings.Contains(vars["options"], "a")},
		Requester: author,
	}, nil
}

// Message is ready to be sent. Close it afterwards to delete the downloaded files.
type Message struct {
	Container discord.ContainerComponent
	Files     []*discord.File

	dir     string
	handles []*os.File
}

func (m *Message) Close() {
	for _, handle := range m.handles {
		_ = handle.Close()
	}
	if err := os.RemoveAll(m.dir); err != nil {
		slog.Warn("failed to delete downloads", slog.Any("err", err))
	}
}

// Build downloads one page of the requested post.
func Build(ctx context.Context, svc *services.Services, req Request) (_ *Message, err error) {
	post, err := svc.Fetch(ctx, req.Link)
	if err != nil {
		return nil, err
	}

	withAudio := req.Options.Audio && post.Audio != nil
	pageSize := maxFiles
	if withAudio {
		pageSize--
	}
	pages := (len(post.Items) + pageSize - 1) / pageSize
	page := min(max(req.Page, 0), pages-1)
	items := post.Items[page*pageSize : min((page+1)*pageSize, len(post.Items))]

	dir, err := os.MkdirTemp("", "aether-")
	if err != nil {
		return nil, err
	}
	message := &Message{dir: dir}
	defer func() {
		if err != nil {
			message.Close()
		}
	}()

	paths, errs := download(ctx, items, dir, max(req.Limit, svc.HostingLimit()))
	view := response.PostView{Post: post, Page: page, Pages: pages}
	for i, path := range paths {
		var url string
		if errs[i] == nil {
			url, errs[i] = message.attach(ctx, svc, path, req)
		}
		if errs[i] != nil {
			view.Skipped++
			slog.Warn("failed to get media", slog.String("url", post.Link.URL), slog.Int("index", i), slog.Any("err", errs[i]))
			continue
		}
		view.Gallery = append(view.Gallery, discord.MediaGalleryItem{
			Media:   discord.UnfurledMediaItem{URL: url},
			Spoiler: req.Options.Spoiler,
		})
	}
	if len(view.Gallery) == 0 {
		return nil, errors.Join(errs...)
	}

	if withAudio {
		path, audioErr := post.Audio(ctx, filepath.Join(dir, "audio"), req.Limit)
		if audioErr == nil {
			view.Audio, audioErr = message.attach(ctx, svc, path, req)
		}
		if audioErr != nil {
			slog.Warn("failed to get audio", slog.String("url", post.Link.URL), slog.Any("err", audioErr))
		}
	}

	view.Buttons = buttons(post.Link, page, pages, req)
	message.Container = response.Post(view)
	return message, nil
}

func download(ctx context.Context, items []media.Item, dir string, limit int64) ([]string, []error) {
	paths, errs := make([]string, len(items)), make([]error, len(items))
	slots := make(chan struct{}, parallelDownloads)
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			paths[i], errs[i] = item.Fetch(ctx, filepath.Join(dir, fmt.Sprintf("%02d", i+1)), limit)
		})
	}
	wg.Wait()
	return paths, errs
}

// attach adds the file to the message, or hosts it on the boosted server if it is too large for that.
func (m *Message) attach(ctx context.Context, svc *services.Services, path string, req Request) (string, error) {
	handle, err := os.Open(path)
	if err != nil {
		return "", err
	}
	m.handles = append(m.handles, handle)
	stat, err := handle.Stat()
	if err != nil {
		return "", err
	}

	name := filepath.Base(path)
	file := discord.NewFile(name, "", handle)
	if stat.Size() > req.Limit {
		return svc.Host(ctx, file, req.Requester)
	}
	m.Files = append(m.Files, file)
	return "attachment://" + name, nil
}

func buttons(link links.Link, page int, pages int, req Request) []discord.ActionRowSubComponent {
	remove := discord.NewSecondaryButton("", "/delete/"+req.Requester.String()).
		WithEmoji(discord.ComponentEmoji{Name: "🗑️"})
	if pages < 2 {
		return []discord.ActionRowSubComponent{remove}
	}

	// The button name keeps the IDs unique when both lead to the same page.
	turn := func(target int, button string, emoji string) discord.ButtonComponent {
		id := fmt.Sprintf("/post/%s/%s/%d/%s/%s/%s", link.Platform, link.ID, (target+pages)%pages, req.Requester, req.Options.encode(), button)
		return discord.NewSecondaryButton("", id).WithEmoji(discord.ComponentEmoji{Name: emoji})
	}
	return []discord.ActionRowSubComponent{
		turn(page-1, "prev", "⬅️"),
		turn(page+1, "next", "➡️"),
		remove,
	}
}

// ErrorNotice explains to users why their link failed.
func ErrorNotice(link links.Link, err error) discord.ContainerComponent {
	switch {
	case errors.Is(err, media.ErrTooLarge):
		return response.TooLarge(link)
	case errors.Is(err, context.DeadlineExceeded):
		return response.TimedOut(link)
	default:
		return response.NotFound(link)
	}
}
