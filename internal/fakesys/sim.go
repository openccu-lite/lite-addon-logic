package fakesys

// The hm-simulator process behind the link specs' fake system: taken over from lite-addon-devices'
// internal/fakesys/sim.go (commit 470fb2b), which starts it the same way.
import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// SimOptions configure the simulator process. It runs with --device-logic: links, virtual channels
// and week programs act as the devices do, so a press of a linked key switches its receiver.
type SimOptions struct {
	// Node is the node binary; "node" (from PATH) by default.
	Node string
	// Script is hm-simulator's command line, index.js of the package; FindSimulator by default.
	Script string
	// Devices is the device file (hm-simulator's --devices); the package's
	// data/fixtures/lab-2026-09.json by default: BidCos-RF, BidCos-Wired and HmIP-RF (VirtualDevices
	// starts empty; the fake system adds a heating group).
	Devices string
	// Log takes the simulator's own log (its stderr); nil discards it.
	Log io.Writer
	// Timeout bounds the start; 30 s by default.
	Timeout time.Duration
}

// Sim is a running hm-simulator.
type Sim struct {
	// Ports are the ports it listens on, by its own names: rfd, wired, hmip, virtual, control.
	Ports map[string]int
	// Devices is the device file it was started with.
	Devices string
	cmd     *exec.Cmd
	done    chan struct{}
	err     error
	http    *http.Client
}

// ErrNoSimulator says hm-simulator is not installed where it is looked for.
var ErrNoSimulator = errors.New("fakesys: hm-simulator is not installed (npm ci in ui/, or HM_SIMULATOR names its index.js)")

// FindSimulator answers hm-simulator's index.js: the one HM_SIMULATOR names, else
// ui/node_modules/hm-simulator/index.js in dir or the first directory above it that has one.
func FindSimulator(dir string) (string, error) {
	if p := os.Getenv("HM_SIMULATOR"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("%w: %v", ErrNoSimulator, err)
		}
		return p, nil
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		p := filepath.Join(dir, "ui", "node_modules", "hm-simulator", "index.js")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", ErrNoSimulator
		}
		dir = up
	}
}

// StartSim starts the simulator on free loopback ports - BidCos-RF, BidCos-Wired, HmIP-RF and
// its control port, no ReGa, no behaviour scripts of its own - and answers once every server
// listens. The context bounds the start only; Close ends the process.
func StartSim(ctx context.Context, o SimOptions) (*Sim, error) {
	if o.Node == "" {
		o.Node = "node"
	}
	if o.Script == "" {
		p, err := FindSimulator(".")
		if err != nil {
			return nil, err
		}
		o.Script = p
	}
	if o.Devices == "" {
		o.Devices = filepath.Join(filepath.Dir(o.Script), "data", "fixtures", "lab-2026-09.json")
	}
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Second
	}
	if o.Log == nil {
		o.Log = io.Discard
	}
	cmd := exec.Command(o.Node, o.Script,
		"--listen-address", "127.0.0.1", "--binrpc-port", "0", "--xmlrpc-port", "0", "--wired-port", "0",
		"--virtual-port", "0", "--control-port", "0", "--no-rega", "--no-behaviors", "--device-logic", "--verbosity", "warn",
		"--devices", o.Devices, "--ports-json", "-")
	cmd.Stderr = o.Log
	cmd.SysProcAttr = sysProcAttr()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("fakesys: start hm-simulator: %w", err)
	}
	s := &Sim{Devices: o.Devices, cmd: cmd, done: make(chan struct{}), http: &http.Client{Timeout: 30 * time.Second}}
	first := make(chan []byte, 1)
	go func() {
		r := bufio.NewReader(out)
		line, _ := r.ReadBytes('\n')
		first <- line
		// what follows is not read: the simulator writes its log to stderr once the ports are out
		_, _ = io.Copy(io.Discard, r)
	}()
	go func() {
		s.err = cmd.Wait()
		close(s.done)
	}()
	t := time.NewTimer(o.Timeout)
	defer t.Stop()
	select {
	case line := <-first:
		if err := json.Unmarshal(bytes.TrimSpace(line), &s.Ports); err != nil || s.Ports["control"] == 0 {
			s.Close()
			return nil, fmt.Errorf("fakesys: hm-simulator did not say its ports: %q", line)
		}
		return s, nil
	case <-t.C:
	case <-ctx.Done():
	}
	s.Close()
	return nil, errors.New("fakesys: hm-simulator did not start in time")
}

// Scenario calls the simulator's scenario API (its control port): `POST /scenario/<call>` with
// the arguments, the answer's result as JSON; a fault is an error with its text.
func (s *Sim) Scenario(ctx context.Context, call string, args ...any) (json.RawMessage, error) {
	if args == nil {
		args = []any{}
	}
	body, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	res, status, err := s.Control(ctx, call, body)
	if err != nil {
		return nil, err
	}
	var out struct {
		Result      json.RawMessage `json:"result"`
		FaultString string          `json:"faultString"`
	}
	if err := json.Unmarshal(res, &out); err != nil {
		return nil, fmt.Errorf("fakesys: scenario %s: %s", call, res)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("fakesys: scenario %s: %d %s", call, status, out.FaultString)
	}
	return out.Result, nil
}

// Control hands a raw scenario request on to the control port and answers its body and status
// (the fake system's /dev/scenario/ route).
func (s *Sim) Control(ctx context.Context, call string, body []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/scenario/%s", s.Ports["control"], call), bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	return b, res.StatusCode, err
}

// Interfaces maps the system's interface names to the simulator's XML-RPC endpoints (rfd and
// BidCos-Wired answer XML-RPC on their BIN-RPC port, as on a CCU).
func (s *Sim) Interfaces() map[string]string {
	out := map[string]string{}
	for name, key := range map[string]string{"BidCos-RF": "rfd", "BidCos-Wired": "wired", "HmIP-RF": "hmip", "VirtualDevices": "virtual"} {
		if p := s.Ports[key]; p != 0 {
			out[name] = fmt.Sprintf("http://127.0.0.1:%d", p)
			if key == "virtual" {
				// VirtualDevices answers on its own path, as hmipserver's does
				out[name] += "/groups"
			}
		}
	}
	return out
}

// Close ends the simulator: SIGTERM, and SIGKILL when it has not gone after five seconds.
func (s *Sim) Close() error {
	select {
	case <-s.done:
		return nil
	default:
	}
	_ = s.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		_ = s.cmd.Process.Kill()
		<-s.done
	}
	return nil
}

// Done is closed when the simulator process has ended.
func (s *Sim) Done() <-chan struct{} { return s.done }
