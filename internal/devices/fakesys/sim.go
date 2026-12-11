// Package fakesys is the fake openccu-lite the daemon's tests, the page's development and its
// Playwright specs run against: lite-rpc - the JSON-RPC calls, the interface list and the event
// stream - in front of an hm-simulator, which answers the calls the way the interface processes
// do (pairing, deleting, firmware, MASTER and LINK paramsets, links, CONFIG_PENDING), and the
// rest of the system's API from the kit's fakelite (the session check's /api/auth/v1/state, the
// metadata). Every later feature of the addon so gets an end-to-end test against real paramset
// behaviour without a CCU.
//
// The simulator is the npm package hm-simulator, run as a process of its own (node), one per
// fake system: StartSim starts it on free ports and reads them from its first line.
package fakesys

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
	"strings"
	"syscall"
	"time"
)

// SimOptions configure the simulator process.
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
	cmd   *exec.Cmd
	done  chan struct{}
	err   error
	http  *http.Client
	// tmp is the device file StartSim wrote (the fixture with ExtraDescriptions), removed by Close.
	tmp string
}

// ExtraDescriptions are prefixes of keys of the package's bundled paramset descriptions that
// the default device file gets besides its own: the descriptions of devices the lab fixture does
// not have, for a test to add with the scenario call addDevice: an HmIP-BBL on 1.6.2 (VERSION 3)
// has the automatic calibration run's MASTER flag, the seeded 1.0.2 has not; the HMIP-WTH of the
// package's own device file has the BOOL parameters its form offers as choices; an HM-CC-RT-DN on
// 1.4 is the BidCos wake-on-radio (BURST) device of the config-pending specs, its descriptions in
// the package's data/fixtures/devices.json.
var ExtraDescriptions = []string{"HmIP-RF/HmIP-BBL/1.6.2/3/", "HmIP-RF/HMIP-WTH/1.0.14/1/", "BidCos-RF/HM-CC-RT-DN/1.4/29/"}

// withDescriptions writes the fixture with the bundled descriptions whose keys begin with one of
// the prefixes into a file of its own and answers its path.
func withDescriptions(fixture, bundled string, prefixes []string) (string, error) {
	var fx map[string]json.RawMessage
	raw, err := os.ReadFile(fixture)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		return "", fmt.Errorf("fakesys: %s: %w", fixture, err)
	}
	var own, all map[string]json.RawMessage
	if err := json.Unmarshal(fx["paramsetDescriptions"], &own); err != nil {
		return "", fmt.Errorf("fakesys: %s: paramsetDescriptions: %w", fixture, err)
	}
	if raw, err = os.ReadFile(bundled); err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		return "", fmt.Errorf("fakesys: %s: %w", bundled, err)
	}
	for key, d := range all {
		for _, p := range prefixes {
			if strings.HasPrefix(key, p) {
				own[key] = d
			}
		}
	}
	if fx["paramsetDescriptions"], err = json.Marshal(own); err != nil {
		return "", err
	}
	out, err := json.Marshal(fx)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", "fakesys-devices-*.json")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(out); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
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
	var tmp string
	if o.Devices == "" {
		dir := filepath.Join(filepath.Dir(o.Script), "data")
		p, err := withDescriptions(filepath.Join(dir, "fixtures", "lab-2026-09.json"), filepath.Join(dir, "paramset-descriptions.json"), ExtraDescriptions)
		if err != nil {
			return nil, err
		}
		o.Devices, tmp = p, p
	}
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Second
	}
	if o.Log == nil {
		o.Log = io.Discard
	}
	cmd := exec.Command(o.Node, o.Script,
		"--listen-address", "127.0.0.1", "--binrpc-port", "0", "--xmlrpc-port", "0", "--wired-port", "0",
		"--virtual-port", "0", "--control-port", "0", "--no-rega", "--no-behaviors", "--verbosity", "warn",
		"--devices", o.Devices, "--ports-json", "-")
	cmd.Stderr = o.Log
	cmd.SysProcAttr = sysProcAttr()
	out, err := cmd.StdoutPipe()
	if err != nil {
		if tmp != "" {
			_ = os.Remove(tmp)
		}
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		if tmp != "" {
			_ = os.Remove(tmp)
		}
		return nil, fmt.Errorf("fakesys: start hm-simulator: %w", err)
	}
	s := &Sim{cmd: cmd, done: make(chan struct{}), http: &http.Client{Timeout: 30 * time.Second}, tmp: tmp}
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
	defer func() {
		if s.tmp != "" {
			_ = os.Remove(s.tmp)
		}
	}()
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

// heatingChannels are a heating group's channels as hmipserver's VirtualDevices has them
// (HmIP-HEATING firmware 1.0.0, VERSION 65536; hm-simulator's lab fixture carries their
// descriptions - another firmware, VERSION or channel type answers ”).
var heatingChannels = []struct {
	typ       string
	paramsets []string
}{
	{"MAINTENANCE", []string{"MASTER", "VALUES"}},
	{"HEATING_CLIMATECONTROL_TRANSCEIVER", []string{"MASTER", "VALUES"}},
	{"HEATING_CLIMATECONTROL_SWITCH_TRANSMITTER", []string{"MASTER"}},
	{"ROTARY_HANDLE_TRANSCEIVER", []string{"MASTER", "VALUES"}},
	{"SWITCH_TRANSMITTER", []string{"MASTER", "VALUES"}},
	{"KEY_TRANSCEIVER", []string{"MASTER"}},
}

// HeatingGroup answers the descriptions of a heating group as hmipserver's VirtualDevices has
// one (HmIP-HEATING, INT000000N, channels 0-5), to be given to the scenario call addDevice on
// "virtual".
func HeatingGroup(address string) []any {
	children := make([]string, len(heatingChannels))
	for i := range heatingChannels {
		children[i] = fmt.Sprintf("%s:%d", address, i)
	}
	out := []any{map[string]any{"ADDRESS": address, "TYPE": "HmIP-HEATING", "CHILDREN": children, "PARENT": "",
		"FIRMWARE": "1.0.0", "VERSION": 65536, "PARAMSETS": []string{"MASTER"}, "FLAGS": 1}}
	for i, c := range heatingChannels {
		out = append(out, map[string]any{"ADDRESS": children[i], "TYPE": c.typ, "PARENT": address, "PARENT_TYPE": "HmIP-HEATING",
			"INDEX": i, "PARAMSETS": c.paramsets, "VERSION": 65536, "FLAGS": 1})
	}
	return out
}

// HeatingRefs are the metadata refs of a heating group's device and its channels.
func HeatingRefs(address string) []string {
	out := []string{address}
	for i := range heatingChannels {
		out = append(out, fmt.Sprintf("%s:%d", address, i))
	}
	return out
}
