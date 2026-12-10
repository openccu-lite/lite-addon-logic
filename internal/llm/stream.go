package llm

import (
	"bufio"
	"context"
	"io"
	"strings"
	"sync"
	"time"
)

// guard cancels a context when nothing arrived for a while: the stream's idle timeout.
type guard struct {
	mu     sync.Mutex
	t      *time.Timer
	d      time.Duration
	cancel context.CancelFunc
	fire   bool
}

func idleGuard(ctx context.Context, d time.Duration) (context.Context, *guard) {
	ctx, cancel := context.WithCancel(ctx)
	g := &guard{d: d, cancel: cancel}
	g.t = time.AfterFunc(d, func() {
		g.mu.Lock()
		g.fire = true
		g.mu.Unlock()
		cancel()
	})
	return ctx, g
}

func (g *guard) kick() { g.t.Reset(g.d) }

func (g *guard) stop() {
	g.t.Stop()
	g.cancel()
}

func (g *guard) fired() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.fire
}

// sseReader reads the data lines of a server-sent event stream: one call per event, the data
// lines of an event joined with a newline. Comments and other fields are skipped.
type sseReader struct {
	r *bufio.Reader
}

func newSSEReader(r io.Reader) *sseReader { return &sseReader{r: bufio.NewReaderSize(r, 64<<10)} }

// next answers the next event's data; io.EOF at the end.
func (s *sseReader) next() (string, error) {
	var data []string
	for {
		line, err := s.r.ReadString('\n')
		if err != nil && (err != io.EOF || line == "") {
			if err == io.EOF && len(data) > 0 {
				return strings.Join(data, "\n"), nil
			}
			return "", err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if len(data) > 0 {
				return strings.Join(data, "\n"), nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
		if err == io.EOF {
			return strings.Join(data, "\n"), nil
		}
	}
}
