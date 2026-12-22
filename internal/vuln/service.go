package vuln

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// pause is how long a service that did not answer is left alone.
const pause = 5 * time.Minute

// service remembers that an outside service did not answer: behind a firewall that drops packets
// every further lookup would only wait for the timeout again, host after host.
type service struct {
	mu    sync.Mutex
	err   error
	until time.Time
	asked time.Time // AskAgain: older answers do not count any more
}

// down returns the last failure while the service is left alone.
func (s *service) down() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().Before(s.until) {
		return s.err
	}
	return nil
}

func (s *service) failed(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err, s.until = err, time.Now().Add(pause)
}

// AskAgain ends the pause after a failure and makes answers from before now too old (the user
// wants to know it now).
func (s *service) AskAgain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.until, s.asked = time.Time{}, time.Now()
}

// MaxAge is how old a cached answer may be: ttl, or less after AskAgain.
func (s *service) MaxAge(ttl time.Duration) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked.IsZero() {
		return ttl
	}
	return max(min(ttl, time.Since(s.asked)), 1)
}

// do sends a request unless the service is left alone; name is for messages. The caller closes the
// body and checks the status.
func (s *service) do(ctx context.Context, c *http.Client, req *http.Request, name string) (*http.Response, error) {
	if err := s.down(); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pk95patch")
	resp, err := c.Do(req)
	if err != nil {
		if ctx.Err() == nil { // our own time was up or the server stops: not the service's fault
			s.failed(err)
		}
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusForbidden, http.StatusProxyAuthRequired, http.StatusTooManyRequests,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		s.failed(fmt.Errorf("%s: HTTP %d", name, resp.StatusCode))
	}
	return resp, nil
}
