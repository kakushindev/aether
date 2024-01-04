package downloader

import (
	"github.com/kakushindev/aether/category"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands"
)

type downloaderCategory struct {
	client client.Client
}

func (c *downloaderCategory) Commands() *[]commands.Command {
	return &[]commands.Command{
		NewDownloadCommand(c.client),
	}
}

func NewDownloaderCategory(client client.Client) category.Category {
	return &downloaderCategory{client}
}
