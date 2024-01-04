package listeners

import (
	"fmt"
	"github.com/disgoorg/disgo/events"
	"github.com/kakushindev/aether/client"
	"log/slog"
)

type Ready interface {
	OnEvent(event *events.Ready)
}

type ready struct {
	client.Client
}

func (r ready) OnEvent(event *events.Ready) {
	slog.Info(fmt.Sprintf("%s is now ready", event.User.Tag()))
}

func NewReady(client client.Client) Ready {
	return &ready{Client: client}
}
