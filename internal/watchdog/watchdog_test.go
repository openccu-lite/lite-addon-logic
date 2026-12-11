package watchdog

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// manager is a service manager's notify socket.
type manager struct {
	path string
	conn *net.UnixConn
}

func listen(t *testing.T) *manager {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notify")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &manager{path: path, conn: conn}
}

// next answers the next state the manager is told, "" when none comes within the time.
func (m *manager) next(wait time.Duration) string {
	buf := make([]byte, 256)
	m.conn.SetReadDeadline(time.Now().Add(wait))
	n, err := m.conn.Read(buf)
	if err != nil {
		return ""
	}
	return string(buf[:n])
}

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, strings.TrimSpace(format+" "+strings.Join(stringsOf(args), " ")))
}

func stringsOf(args []any) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i], _ = a.(string)
	}
	return out
}

func (l *logs) all() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

// Without the manager's socket nothing is sent and nothing fails.
func TestWithoutAManager(t *testing.T) {
	n, every, err := Open(env(nil))
	if n != nil || every != 0 || err != nil {
		t.Fatalf("no socket: %v %v %v", n, every, err)
	}
	if err := n.Send("READY=1"); err != nil {
		t.Fatal(err)
	}
	n.Close()
	done := make(chan struct{})
	go func() {
		Run(context.Background(), n, time.Millisecond, func() error { t.Error("asked without a manager"); return nil }, t.Logf)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return without a manager")
	}
	for _, bad := range []string{"relative/path", "x"} {
		if _, _, err := Open(env(map[string]string{"NOTIFY_SOCKET": bad})); err == nil {
			t.Errorf("NOTIFY_SOCKET %q was taken", bad)
		}
	}
	if _, _, err := Open(env(map[string]string{"NOTIFY_SOCKET": filepath.Join(t.TempDir(), "nobody")})); err == nil {
		t.Error("a socket nobody listens on was taken")
	}
}

// The interval is half the watchdog time the manager set.
func TestInterval(t *testing.T) {
	m := listen(t)
	for _, c := range []struct {
		usec, pid string
		want      time.Duration
	}{
		{"", "", DefaultInterval},
		{"30000000", "", 15 * time.Second},
		{"30000000", strconv.Itoa(os.Getpid()), 15 * time.Second},
		// the manager started a script that started the daemon: the time is the daemon's too
		{"30000000", "1", 15 * time.Second},
		{"nonsense", "", DefaultInterval},
		{"0", "", DefaultInterval},
		{"-5", "", DefaultInterval},
		{"1", "", time.Millisecond},
	} {
		n, every, err := Open(env(map[string]string{"NOTIFY_SOCKET": m.path, "WATCHDOG_USEC": c.usec, "WATCHDOG_PID": c.pid}))
		if err != nil || every != c.want {
			t.Errorf("WATCHDOG_USEC=%q WATCHDOG_PID=%q: %v, %v; want %v", c.usec, c.pid, every, err, c.want)
		}
		n.Close()
	}
}

// The states arrive as sd_notify's datagrams; an abstract socket's name is taken too.
func TestSend(t *testing.T) {
	m := listen(t)
	n, _, err := Open(env(map[string]string{"NOTIFY_SOCKET": m.path}))
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	for _, state := range []string{"READY=1", "WATCHDOG=1", "STOPPING=1"} {
		if err := n.Send(state); err != nil {
			t.Fatal(err)
		}
		if got := m.next(5 * time.Second); got != state {
			t.Fatalf("the manager was told %q, want %q", got, state)
		}
	}
	name := "@lite-addon-logic-test-" + strconv.Itoa(os.Getpid())
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: "\x00" + name[1:], Net: "unixgram"})
	if err != nil {
		t.Skipf("no abstract sockets here: %v", err)
	}
	defer conn.Close()
	a, _, err := Open(env(map[string]string{"NOTIFY_SOCKET": name}))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Send("WATCHDOG=1"); err != nil {
		t.Fatal(err)
	}
	if got := (&manager{conn: conn}).next(5 * time.Second); got != "WATCHDOG=1" {
		t.Fatalf("the abstract socket was told %q", got)
	}
}

// The daemon says "alive" while its engine answers, and stops saying so when the engine reports
// that something is wrong or does not answer at all - then the manager's time runs out.
func TestRun(t *testing.T) {
	m := listen(t)
	n, _, err := Open(env(map[string]string{"NOTIFY_SOCKET": m.path}))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	state := "ok"
	release := make(chan struct{})
	alive := func() error {
		mu.Lock()
		s := state
		mu.Unlock()
		switch s {
		case "wrong":
			return errors.New("the time modules' timer is overdue by 1m0s")
		case "hang":
			<-release
		}
		return nil
	}
	set := func(s string) { mu.Lock(); state = s; mu.Unlock() }
	l := &logs{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { Run(ctx, n, 20*time.Millisecond, alive, l.logf); close(done) }()
	for i := 0; i < 3; i++ {
		if got := m.next(5 * time.Second); got != "WATCHDOG=1" {
			t.Fatalf("sign of life %d: %q", i, got)
		}
	}
	// something is wrong: silence
	set("wrong")
	for m.next(100*time.Millisecond) != "" {
	}
	if got := m.next(150 * time.Millisecond); got != "" {
		t.Fatalf("said %q while the engine reported a fault", got)
	}
	// in order again: alive again
	set("ok")
	if got := m.next(5 * time.Second); got != "WATCHDOG=1" {
		t.Fatalf("after the fault: %q", got)
	}
	// the engine hangs: silence, for as long as it hangs
	set("hang")
	for m.next(100*time.Millisecond) != "" {
	}
	if got := m.next(150 * time.Millisecond); got != "" {
		t.Fatalf("said %q while the engine hung", got)
	}
	set("ok")
	close(release)
	if got := m.next(5 * time.Second); got != "WATCHDOG=1" {
		t.Fatalf("after the hang: %q", got)
	}
	cancel()
	<-done
	log := l.all()
	for _, want := range []string{"not saying alive: the time modules' timer is overdue by 1m0s", "alive again", "not saying alive: the engine does not answer"} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q:\n%s", want, log)
		}
	}
	if strings.Count(log, "timer is overdue") != 1 {
		t.Errorf("a fault that lasts is logged more than once:\n%s", log)
	}

	// the end comes while the engine hangs: Run returns all the same
	hang := make(chan struct{})
	defer close(hang)
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() {
		Run(ctx, n, 10*time.Millisecond, func() error { <-hang; return nil }, l.logf)
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not end while the engine hung")
	}
	// ... and at once, before the first answer
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	Run(ctx, n, time.Hour, func() error { <-hang; return nil }, l.logf)

	// a manager that is gone: the sign of life cannot be given, and that is said once
	n.Close()
	l = &logs{}
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() { Run(ctx, n, 5*time.Millisecond, func() error { return nil }, l.logf); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(l.all(), "does not take the sign of life") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond)
	cancel()
	<-done
	if got := strings.Count(l.all(), "does not take the sign of life"); got != 1 {
		t.Fatalf("a manager that is gone was logged %d times:\n%s", got, l.all())
	}
}

// The manifest asks the system for the watchdog time the daemon is built for.
func TestManifest(t *testing.T) {
	data, err := os.ReadFile("../../addon/openccu-lite.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Runtime struct {
			Daemon          bool `json:"daemon"`
			WatchdogSeconds int  `json:"watchdog_seconds"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if !m.Runtime.Daemon || m.Runtime.WatchdogSeconds != Seconds {
		t.Errorf("the manifest's runtime: %+v, want watchdog_seconds %d", m.Runtime, Seconds)
	}
}
