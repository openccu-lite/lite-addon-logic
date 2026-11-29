package system

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// The usage of key datapoints: an HmIP key - of a remote control, a wall button, a keypad -
// reports its presses to the system only while somebody has said that its datapoint is used. On
// a CCU, ReGa says it for every key a program uses (reportValueUsage); on openccu-lite the
// addons say it themselves, so Logic does for the keys its programs' conditions name - as the
// alarm addon does for its control devices.
//
// reportValueUsage(address, datapoint, count) is per datapoint of a channel, and the interface
// process keeps one count per datapoint, whoever sent it: it is set, not added to. So the count
// sent is the number of condition lines that name the datapoint (a key in two programs: 2), and
// 0 when the last one went away. BidCos-RF keys report their presses without it and are not
// told.
//
// What the process took is remembered; what it did not take ("false": the device must be
// reached first) or a call that failed is said again every Retry, and whenever the programs
// change. After a start every use is said again; a use that went away while the daemon did not
// run is not taken back. A system whose lite-rpc does not let the addon make the call (an
// occulited that still has it in rpc:configure) is said once in the log and asked again at the
// same pace.

// UsageInterface is the interface whose keys are told that they are used.
const UsageInterface = "HmIP-RF"

// UsageRetry is how often what the interface process did not take is said again.
const UsageRetry = 10 * time.Minute

// UsageTimeout bounds one call.
const UsageTimeout = 20 * time.Second

// IsKeyParam says whether a datapoint is a key's press: PRESS_SHORT, PRESS_LONG, and a keypad's
// PRESS_LOCK and PRESS_UNLOCK.
func IsKeyParam(param string) bool { return strings.HasPrefix(param, "PRESS_") }

// KeyUses keeps of a set of uses the key datapoints of UsageInterface.
func KeyUses(uses map[model.Ref]int) map[model.Ref]int {
	out := map[model.Ref]int{}
	for r, n := range uses {
		if r.Interface == UsageInterface && IsKeyParam(r.Param) && n > 0 {
			out[r] = n
		}
	}
	return out
}

// UsageSink answers how often the programs' conditions name each device datapoint
// (engine.LineUses).
type UsageSink interface {
	LineUses() map[model.Ref]int
}

// RPCCaller is the slice of the kit's client that makes one call.
type RPCCaller interface {
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
}

// Usage tells the interface process which key datapoints the programs use.
type Usage struct {
	Lite RPCCaller
	Sink UsageSink
	// Retry and Timeout: UsageRetry and UsageTimeout when zero.
	Retry   time.Duration
	Timeout time.Duration
	Log     func(format string, args ...any)

	mu   sync.Mutex
	kick chan struct{}
	told map[model.Ref]int
	// said is what the log last said about a datapoint, refused whether it said that lite-rpc
	// refuses the call: each is said once
	said    map[model.Ref]string
	refused bool
}

func (u *Usage) init() {
	if u.kick == nil {
		u.kick = make(chan struct{}, 1)
		u.told, u.said = map[model.Ref]int{}, map[model.Ref]string{}
	}
}

// Kick tells it that the programs may have changed.
func (u *Usage) Kick() {
	u.mu.Lock()
	u.init()
	k := u.kick
	u.mu.Unlock()
	select {
	case k <- struct{}{}:
	default:
	}
}

// Told answers the counts the interface process took.
func (u *Usage) Told() map[model.Ref]int {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make(map[model.Ref]int, len(u.told))
	for r, n := range u.told {
		out[r] = n
	}
	return out
}

// Sync says every count that differs from what the process took; it answers whether all were
// taken.
func (u *Usage) Sync(ctx context.Context) bool {
	want := KeyUses(u.Sink.LineUses())
	u.mu.Lock()
	u.init()
	todo := map[model.Ref]int{}
	for r, n := range want {
		if u.told[r] != n {
			todo[r] = n
		}
	}
	for r := range u.told {
		if _, used := want[r]; !used {
			todo[r] = 0
		}
	}
	u.mu.Unlock()
	refs := make([]model.Ref, 0, len(todo))
	for r := range todo {
		refs = append(refs, r)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].String() < refs[j].String() })
	timeout := u.Timeout
	if timeout <= 0 {
		timeout = UsageTimeout
	}
	all := true
	for _, r := range refs {
		if ctx.Err() != nil {
			return false
		}
		n := todo[r]
		cctx, cancel := context.WithTimeout(ctx, timeout)
		raw, err := u.Lite.Call(cctx, r.Interface, "reportValueUsage", r.Address, r.Param, n)
		cancel()
		if ctx.Err() != nil {
			return false
		}
		var rpcErr *litesource.RPCError
		if errors.As(err, &rpcErr) && rpcErr.Code == -32601 {
			// lite-rpc refuses the method: an older system - every other key would hear the same
			u.mu.Lock()
			if !u.refused && u.Log != nil {
				u.Log("the system does not let the addon say which HmIP keys the programs use (%v): their presses may not be reported until openccu-lite is updated; asked again every %s", err, u.retry())
			}
			u.refused = true
			u.mu.Unlock()
			return false
		}
		var took bool
		what := ""
		switch {
		case err != nil:
			what = "failed: " + err.Error()
		case json.Unmarshal(raw, &took) != nil || !took:
			what = "not taken yet (the device must be reached first)"
		}
		u.mu.Lock()
		if what == "" {
			if n == 0 {
				delete(u.told, r)
			} else {
				u.told[r] = n
			}
			what = "taken"
			u.refused = false
		} else {
			all = false
		}
		if u.said[r] != what && u.Log != nil {
			u.Log("key usage %s = %d: %s", r, n, what)
		}
		u.said[r] = what
		u.mu.Unlock()
	}
	return all
}

func (u *Usage) retry() time.Duration {
	if u.Retry > 0 {
		return u.Retry
	}
	return UsageRetry
}

// Run says what is used, at once, whenever it is kicked, and again every Retry while something
// was not taken, until ctx ends.
func (u *Usage) Run(ctx context.Context) {
	u.mu.Lock()
	u.init()
	kick := u.kick
	u.mu.Unlock()
	for ctx.Err() == nil {
		var again <-chan time.Time
		if !u.Sync(ctx) {
			again = time.After(u.retry())
		}
		select {
		case <-ctx.Done():
		case <-kick:
		case <-again:
		}
	}
}
