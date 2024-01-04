package general

import (
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands"
)

type generalCategory struct {
	client client.Client
}

func (c *generalCategory) Commands() *[]commands.Command {
	return &[]commands.Command{
		NewPingCommand(c.client),
	}
}

func NewGeneralCategory(client client.Client) commands.Category {
	return &generalCategory{client}
}
