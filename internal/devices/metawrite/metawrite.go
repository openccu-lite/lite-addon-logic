// Package metawrite writes the system's metadata (occulited's docs/meta-api.md) with the addon's
// own token (scope meta:write): the names, rooms and functions of devices and channels as one
// bulk revision, and the rooms and functions themselves (the nodes of the enums "room" and
// "function"). The kit's client reads the metadata and patches one object; what the addon
// needs beyond that - a write of many objects that is all or nothing, a delete, the nodes - is
// here, so the kit is not changed for one addon.
package metawrite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
)

// Client writes the metadata of one system.
type Client struct {
	base string
	http *http.Client
}

// New makes a client of base (http://127.0.0.1 by default) with the addon's token source.
func New(base string, token addonkit.TokenSource) *Client {
	if base == "" {
		base = "http://127.0.0.1"
	}
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{Transport: &addonkit.AuthTransport{Source: token}, Timeout: 30 * time.Second}}
}

// Error is an answer that was not 2xx (or 304): the status and the store's error code.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("metadata: %d %s: %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("metadata: %d %s", e.Status, e.Code)
}

// Code answers the store's error code of err ("" when it is no answer of the store).
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Patch is one object's change: a field left nil is left alone; Enums replaces the memberships
// (an empty slice: none).
type Patch struct {
	Name  *string   `json:"name,omitempty"`
	Enums *[]string `json:"enums,omitempty"`
}

// Bulk applies set and delete as one revision, all or nothing (POST /objects:bulk), and answers
// the revision after it.
func (c *Client) Bulk(ctx context.Context, set map[string]Patch, del []string) (int64, error) {
	if del == nil {
		del = []string{}
	}
	return c.send(ctx, http.MethodPost, "/api/meta/v1/objects:bulk", map[string]any{"set": set, "delete": del})
}

// CreateNode adds a node to an enum (POST /enums/{enum}/nodes): below parent, a path such as
// "room/og", or at the root when parent is ""; at position among its siblings, or at their end
// when position is negative.
func (c *Client) CreateNode(ctx context.Context, enum, parent, id string, name map[string]string, position int) (int64, error) {
	body := map[string]any{"parent": nil, "id": id, "name": name}
	if parent != "" {
		body["parent"] = parent
	}
	if position >= 0 {
		body["position"] = position
	}
	return c.send(ctx, http.MethodPost, "/api/meta/v1/enums/"+url.PathEscape(enum)+"/nodes", body)
}

// RenameNode names a node anew (PATCH /enums/{enum}/nodes/{path}); path is the node's path
// below the enum ("og/bad").
func (c *Client) RenameNode(ctx context.Context, enum, path string, name map[string]string) (int64, error) {
	return c.send(ctx, http.MethodPatch, "/api/meta/v1/enums/"+url.PathEscape(enum)+"/nodes/"+escapePath(path), map[string]any{"name": name})
}

// DeleteNode removes a node and its subtree; detach takes it off every object that has it in
// the same revision (without, a node with members is refused: has-members).
func (c *Client) DeleteNode(ctx context.Context, enum, path string, detach bool) (int64, error) {
	p := "/api/meta/v1/enums/" + url.PathEscape(enum) + "/nodes/" + escapePath(path)
	if detach {
		p += "?members=detach"
	}
	return c.send(ctx, http.MethodDelete, p, nil)
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func (c *Client) send(ctx context.Context, method, path string, body any) (int64, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	var out struct {
		Revision int64  `json:"revision"`
		Error    string `json:"error"`
		Message  string `json:"message"`
	}
	_ = json.Unmarshal(data, &out)
	if res.StatusCode/100 != 2 && res.StatusCode != http.StatusNotModified {
		return 0, &Error{Status: res.StatusCode, Code: out.Error, Message: out.Message}
	}
	return out.Revision, nil
}
