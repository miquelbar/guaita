package request

import (
	"context"
	"errors"
	"net"
	"net/url"
	"time"
)

func LoopbackURL(value, scheme string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != scheme || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Port() == "" || !net.ParseIP(u.Hostname()).IsLoopback() {
		return nil, errors.New("agent endpoint must use a loopback IP and explicit port")
	}
	return u, nil
}

func reconnect(ctx context.Context, run func(context.Context) error) {
	delay := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		_ = run(ctx)
		if time.Since(started) > 10*time.Second {
			delay = time.Second
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		delay = min(2*delay, 10*time.Second)
	}
}
