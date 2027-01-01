package request

import (
	"context"
	"sync"
	"time"
)

// A link outlives an idle transport loss, never an explicit unlink. Reload
// through the same pinned profile and replace the snapshot atomically.
type reconnectable interface {
	Conversation
	mayReconnect() bool
}
type reconnectLink struct {
	open    func(context.Context) (reconnectable, error)
	mu      sync.RWMutex
	current reconnectable
	ctx     context.Context
	cancel  context.CancelFunc
	changed chan struct{}
}

func (p acpProfile) Link(ctx context.Context, id string, store *Store) (Conversation, error) {
	return connectPinned(ctx, id, func(ctx context.Context) (reconnectable, error) { return p.connect(ctx, id, store) })
}
func (c *acpChat) mayReconnect() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.page.Turn == ""
}

func connectPinned(ctx context.Context, id string, open func(context.Context) (reconnectable, error)) (Conversation, error) {
	chat, err := open(ctx)
	if err != nil {
		return nil, err
	}
	if chat.Metadata().ID != id {
		chat.Close()
		return nil, ErrUnavailable
	}
	lifetime, cancel := context.WithCancel(context.Background())
	link := &reconnectLink{current: chat, ctx: lifetime, cancel: cancel, changed: make(chan struct{}, 1), open: open}
	go link.follow(chat)
	return link, nil
}
func (l *reconnectLink) Metadata() ThreadInfo    { return l.chat().Metadata() }
func (l *reconnectLink) Events() <-chan struct{} { return l.changed }
func (l *reconnectLink) Done() <-chan struct{}   { return l.ctx.Done() }
func (l *reconnectLink) chat() reconnectable     { l.mu.RLock(); defer l.mu.RUnlock(); return l.current }
func (l *reconnectLink) Page(ctx context.Context, cursor string) (ChatPage, error) {
	return l.chat().Page(ctx, cursor)
}
func (l *reconnectLink) Send(ctx context.Context, rev, nonce, text, model string) (string, error) {
	return l.chat().Send(ctx, rev, nonce, text, model)
}
func (l *reconnectLink) Close() { l.cancel(); l.chat().Close() }
func (l *reconnectLink) notify() {
	select {
	case l.changed <- struct{}{}:
	default:
	}
}
func (l *reconnectLink) follow(c reconnectable) {
	defer l.Close()
	for {
		select {
		case <-l.Done():
			return
		case <-c.Events():
			l.notify()
		case <-c.Done():
			l.notify()
			// Never start a second worker while a previous turn may be running.
			if !c.mayReconnect() {
				return
			}
			var next reconnectable
			for _, delay := range []time.Duration{time.Second, 3 * time.Second, 9 * time.Second} {
				select {
				case <-l.Done():
					return
				case <-time.After(delay):
				}
				ctx, cancel := context.WithTimeout(l.ctx, 12*time.Second)
				candidate, err := l.open(ctx)
				cancel()
				if err == nil {
					if candidate.Metadata().ID != c.Metadata().ID {
						candidate.Close()
						return
					}
					next = candidate
					break
				}
			}
			if next == nil {
				return
			}
			l.mu.Lock()
			if l.ctx.Err() != nil {
				l.mu.Unlock()
				next.Close()
				return
			}
			c = next
			l.current = c
			l.mu.Unlock()
			l.notify()
		}
	}
}
