// Package sysapi reads (and, where an addon may, writes) occulited's system API
// (/api/system/v1/…, occulited's docs/system-api.md) with the addon's own token: why an HmIP
// pairing failed (system:read), the device firmware's state. The kit's client covers lite-rpc
// and the metadata; these few routes of the system API are here, so the kit is not changed for
// one addon.
package sysapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
)

// Client talks to one system.
type Client struct {
	base string
	http *http.Client
}

// New makes a client of base (http://127.0.0.1 by default) with the addon's token source. Its
// timeout is only the last guard: a group change chains several hmipserver calls of up to 30 s each
// on the system, so the callers' contexts (90 s for the group editor) set the real limit.
func New(base string, token addonkit.TokenSource) *Client {
	if base == "" {
		base = "http://127.0.0.1"
	}
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{Transport: &addonkit.AuthTransport{Source: token}, Timeout: 120 * time.Second}}
}

// Error is an answer that was not 2xx: the status and the system's error code.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("system: %d %s: %s", e.Status, e.Code, e.Message)
}

// Text is a sentence of the system in the two languages.
type Text struct {
	EN string `json:"en"`
	DE string `json:"de"`
}

// Attempt is one HmIP device's pairing attempt as hmipserver's lines tell it.
type Attempt struct {
	SGTIN   string `json:"sgtin"`
	Address string `json:"address,omitempty"`
	// Outcome is what the lines say (included, asked, key-mismatch, rejected, aborted, …),
	// Reason what it means (key-server-refused, no-key, …; "" for a pairing that worked).
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
	// Failed: the pairing failed for a reason that needs a hand.
	Failed  bool   `json:"failed"`
	At      string `json:"at,omitempty"`
	Message *Text  `json:"message,omitempty"`
}

// Pairing is GET /radio/hmip/pairing's answer.
type Pairing struct {
	// Now is the system's clock: the start of a window, passed back as since.
	Now           string    `json:"now"`
	KeyServerMode string    `json:"keyserver_mode"`
	Attempts      []Attempt `json:"attempts"`
}

// Pairing reads the HmIP pairing attempts of this boot, or since a time the system gave
// (system:read).
func (c *Client) Pairing(ctx context.Context, since string) (*Pairing, error) {
	p := "/api/system/v1/radio/hmip/pairing"
	if since != "" {
		p += "?since=" + url.QueryEscape(since)
	}
	var out Pairing
	if err := c.Do(ctx, http.MethodGet, p, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Transfer is a device's background firmware transfer as hmipserver's journal tells it
// (occulited's devices[].transfer, and the `firmware` message of lite-rpc's stream).
type Transfer struct {
	// State is running, paused, interrupted or done.
	State string `json:"state"`
	// Percent of the image, -1 while no progress was seen.
	Percent int `json:"percent"`
	// Unit is "blocks" when the numbers are the multicast handler's blocks.
	Unit string `json:"unit,omitempty"`
	// Reason: why it waits or was interrupted (unreachable, duty-cycle).
	Reason string `json:"reason,omitempty"`
	// ETASeconds is the time left, nil while it is not known.
	ETASeconds *int64 `json:"eta_seconds"`
}

// FirmwareDevice is one paired device of GET /firmware.
type FirmwareDevice struct {
	Interface         string `json:"interface"`
	Address           string `json:"address"`
	Type              string `json:"type"`
	Firmware          string `json:"firmware"`
	AvailableFirmware string `json:"available_firmware,omitempty"`
	// Updatable is the interface's UPDATABLE, nil when it does not say.
	Updatable   *bool  `json:"updatable,omitempty"`
	UpdateState string `json:"update_state,omitempty"`
	// Latest is eQ-3's version for the type; NotListed: eQ-3 lists none.
	Latest          string    `json:"latest,omitempty"`
	NotListed       bool      `json:"not_listed,omitempty"`
	UpdateAvailable bool      `json:"update_available"`
	RadioModule     bool      `json:"radio_module,omitempty"`
	Transfer        *Transfer `json:"transfer,omitempty"`
}

// Firmware is GET /firmware's answer, the part the addon reads: whether the system fetches device
// firmware from eQ-3 at all, when it last did, and the devices.
type Firmware struct {
	Enabled bool             `json:"enabled"`
	LastRun string           `json:"last_run,omitempty"`
	Devices []FirmwareDevice `json:"devices"`
}

// Firmware reads the system's device firmware state (system:read).
func (c *Client) Firmware(ctx context.Context) (*Firmware, error) {
	var out Firmware
	if err := c.Do(ctx, http.MethodGet, "/api/system/v1/firmware", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Health is the part of GET /radio/health the addon reads: an interface's duty cycle is at 80 %
// or more.
type Health struct {
	Busy          bool   `json:"busy"`
	BusyInterface string `json:"busy_interface,omitempty"`
}

// Health reads whether the radio is busy (system:read).
func (c *Client) Health(ctx context.Context) (*Health, error) {
	var out Health
	if err := c.Do(ctx, http.MethodGet, "/api/system/v1/radio/health", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Groups reads and writes the heating groups (occulited's /groups: reads system:read, writes
// rpc:configure). The answers go to the page as the system gave them, so they stay raw.
func (c *Client) Groups(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	var out json.RawMessage
	if err := c.Do(ctx, method, "/api/system/v1/groups"+path, body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Do sends one request and decodes a JSON answer into out (nil: dropped).
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode/100 != 2 {
		var e struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &e)
		return &Error{Status: res.StatusCode, Code: e.Error, Message: e.Message}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}
