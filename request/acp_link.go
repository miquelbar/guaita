package request

import (
	"context"
	"sync"
	"time"
)

// A link outlives an idle transport loss, never an explicit unlink. Reload
// through the same pinned profile and replace the snapshot atomically.
type acpLink struct {
	mu      sync.RWMutex
	current *acpChat
	ctx     context.Context
	cancel  context.CancelFunc
	changed chan struct{}
	info    ThreadInfo
}

func (p acpProfile) Link(ctx context.Context, id string, store *Store) (Conversation, error) {
	chat, err := p.connect(ctx, id, store)
	if err != nil {
		return nil, err
	}
	lifetime, cancel := context.WithCancel(context.Background())
	link := &acpLink{current: chat, ctx: lifetime, cancel: cancel, changed: make(chan struct{}, 1), info: p.info()}
	go link.follow(chat)
	return link, nil
}
func (l *acpLink) Metadata() ThreadInfo    { return l.info }
func (l *acpLink) Events() <-chan struct{} { return l.changed }
func (l *acpLink) Done() <-chan struct{}   { return l.ctx.Done() }
func (l *acpLink) chat() *acpChat          { l.mu.RLock(); defer l.mu.RUnlock(); return l.current }
func (l *acpLink) Page(ctx context.Context, cursor string) (ChatPage, error) {
	return l.chat().Page(ctx, cursor)
}
func (l *acpLink) Send(ctx context.Context, rev, nonce, text, model string) (string, error) {
	return l.chat().Send(ctx, rev, nonce, text, model)
}
func (l *acpLink) Close() { l.cancel(); l.chat().Close() }
func (l *acpLink) notify() {
	select {
	case l.changed <- struct{}{}:
	default:
	}
}
func (l *acpLink) follow(c *acpChat) {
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
			c.mu.Lock()
			busy := c.page.Turn != ""
			c.mu.Unlock()
			if busy {
				return
			}
			var next *acpChat
			for _, delay := range []time.Duration{time.Second, 3 * time.Second, 9 * time.Second} {
				select {
				case <-l.Done():
					return
				case <-time.After(delay):
				}
				ctx, cancel := context.WithTimeout(l.ctx, 12*time.Second)
				next, _ = c.connect(ctx, c.SessionID, c.store)
				cancel()
				if next != nil {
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
