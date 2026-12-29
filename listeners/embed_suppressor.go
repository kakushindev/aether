package listeners

import (
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
)

// embedSuppressor hides the embeds of a message once Discord has added them and the bot has replied.
// Discord adds embeds in a later message update, and suppressing before that has no effect.
type embedSuppressor struct {
	suppress func(message discord.Message)
	ttl      time.Duration

	mu      sync.Mutex
	pending map[snowflake.ID]*pendingEmbed
}

type pendingEmbed struct {
	message discord.Message
	replied bool
}

func newEmbedSuppressor(ttl time.Duration, suppress func(message discord.Message)) *embedSuppressor {
	return &embedSuppressor{suppress: suppress, ttl: ttl, pending: map[snowflake.ID]*pendingEmbed{}}
}

// Watch must be called before the message's updates are handled.
func (s *embedSuppressor) Watch(message discord.Message) {
	s.mu.Lock()
	s.pending[message.ID] = &pendingEmbed{message: message}
	s.mu.Unlock()
	time.AfterFunc(s.ttl, func() { s.Cancel(message.ID) })
}

// Update records the newest state of a watched message.
func (s *embedSuppressor) Update(message discord.Message) {
	s.advance(message.ID, func(p *pendingEmbed) { p.message = message })
}

// Replied allows the embeds to be hidden, as the reply replaces them.
func (s *embedSuppressor) Replied(id snowflake.ID) {
	s.advance(id, func(p *pendingEmbed) { p.replied = true })
}

// Cancel leaves the embeds visible.
func (s *embedSuppressor) Cancel(id snowflake.ID) {
	s.mu.Lock()
	delete(s.pending, id)
	s.mu.Unlock()
}

func (s *embedSuppressor) advance(id snowflake.ID, change func(p *pendingEmbed)) {
	s.mu.Lock()
	p, ok := s.pending[id]
	if !ok {
		s.mu.Unlock()
		return
	}
	change(p)
	ready := p.replied && len(p.message.Embeds) > 0
	if ready {
		delete(s.pending, id)
	}
	s.mu.Unlock()

	if ready {
		go s.suppress(p.message)
	}
}
