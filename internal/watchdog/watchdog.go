// Package watchdog tells the system's service manager that the daemon is alive: sd_notify's
// datagrams to the socket the manager names in NOTIFY_SOCKET. With a watchdog time set for the
// service (WATCHDOG_USEC), the manager restarts a daemon that stops saying so - a daemon that
// hangs, which nobody else would notice. Without the socket nothing is sent and nothing is
// needed: the package then does nothing.
//
// The daemon says it is alive only after it asked its engine (the check Run is given): a
// process whose engine no longer answers is not alive, whatever else of it still runs.
package watchdog

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"
)

// Seconds is the watchdog time the addon's manifest asks the system for
// (runtime.watchdog_seconds): a daemon that has not said "alive" for this long is restarted. A
// system that does not know the key ignores it; the daemon then is not watched.
const Seconds = 60

// DefaultInterval is how often the daemon says it is alive when the manager names a socket and
// no watchdog time.
const DefaultInterval = 10 * time.Second

// Notifier sends states to the service manager.
type Notifier struct {
	conn net.Conn
}

// Open answers a notifier for the socket NOTIFY_SOCKET names, nil when the variable is not set
// (the daemon was not started by a manager that listens), and how often to say "alive": half
// the watchdog time the manager set (WATCHDOG_USEC), DefaultInterval without one.
func Open(getenv func(string) string) (*Notifier, time.Duration, error) {
	name := getenv("NOTIFY_SOCKET")
	if name == "" {
		return nil, 0, nil
	}
	if name[0] != '/' && name[0] != '@' {
		return nil, 0, fmt.Errorf("NOTIFY_SOCKET %q is neither a path nor an abstract socket", name)
	}
	if name[0] == '@' {
		// an abstract socket: its name starts with a zero byte
		name = "\x00" + name[1:]
	}
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: name, Net: "unixgram"})
	if err != nil {
		return nil, 0, err
	}
	// (WATCHDOG_PID names the process the manager started; where that was a start script, the
	// daemon is its child and the time is meant for it all the same. Saying "alive" to a
	// manager that does not watch this process costs nothing.)
	every := DefaultInterval
	if usec, err := strconv.ParseInt(getenv("WATCHDOG_USEC"), 10, 64); err == nil && usec > 0 {
		every = max(time.Duration(usec)*time.Microsecond/2, time.Millisecond)
	}
	return &Notifier{conn: conn}, every, nil
}

// Send tells the manager a state: "READY=1", "WATCHDOG=1", "STOPPING=1". A nil notifier sends
// nothing.
func (n *Notifier) Send(state string) error {
	if n == nil {
		return nil
	}
	_, err := n.conn.Write([]byte(state))
	return err
}

// Close ends the notifier.
func (n *Notifier) Close() {
	if n != nil {
		n.conn.Close()
	}
}

// Run says "alive" every interval until ctx ends - each time only after alive answered without
// an error, and within the interval: a check that hangs or fails is a daemon that is not alive,
// and the manager's watchdog time runs out. What is wrong is logged when it begins and when it
// is over, not at every turn. A nil notifier returns at once.
func Run(ctx context.Context, n *Notifier, every time.Duration, alive func() error, logf func(format string, args ...any)) {
	if n == nil {
		return
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	said := ""
	note := func(msg string) {
		if msg != said {
			said = msg
			if msg == "" {
				msg = "alive again"
			}
			logf("watchdog: %s", msg)
		}
	}
	for {
		answer := make(chan error, 1)
		go func() { answer <- alive() }()
		select {
		case <-ctx.Done():
			return
		case err := <-answer:
			switch {
			case err != nil:
				note("not saying alive: " + err.Error())
			default:
				if err := n.Send("WATCHDOG=1"); err != nil {
					note("the service manager does not take the sign of life: " + err.Error())
				} else {
					note("")
				}
			}
		case <-tick.C:
			note("not saying alive: the engine does not answer")
			// the check still runs: wait for it (or the end) before asking again
			select {
			case <-ctx.Done():
				return
			case <-answer:
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
