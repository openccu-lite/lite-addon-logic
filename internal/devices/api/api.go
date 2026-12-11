// Package api is the devices area's part of Logic's page API (decision D-129: the device
// management of lite-addon-devices, ported into Logic): the device model, its event stream, the
// Posteingang, the names, rooms and functions with their undo, a device's settings and function
// test, and the system's device pictures. Logic's httpapi mounts it on its own mux behind its
// administer guard and CSRF check; the routes are the page's own, not a contract for other
// software.
//
// The routes: everything about devices under /api/v1/devices/ - the list is
// /api/v1/devices/view, because GET /api/v1/devices is the program editor's device picker -
// and the editor of the rooms and functions under /api/v1/taxonomy/, the teach-in under
// /api/v1/teach-in/, the firmware batch under /api/v1/firmware and the heating groups under
// /api/v1/groups (beside, not below, a device's /api/v1/devices/{iface}/{address}/…, so that
// neither shadows the other).
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/devdb"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
)

// Options configure the devices area's API.
type Options struct {
	// Model is the device model the list is answered from.
	Model Devices
	// Images fetches the system's device pictures (devdb.Catalog); nil: none.
	Images Images
	// Inbox writes the Posteingang (inbox.Inbox), Tester runs the function test (functest.Tester),
	// Taxonomy edits the rooms and functions, Undos takes a write back; nil: the routes answer 503.
	Inbox    Inbox
	Tester   Tester
	Taxonomy Taxonomy
	Undos    Undos
	// Settings reads and writes the devices' MASTER paramsets (settings.Service); nil: 503.
	Settings Settings
	// TeachIn is the teach-in dialog's session (teachin.Session), Removal deletes and exchanges
	// devices (removal.Service); nil: their routes answer 503.
	TeachIn TeachIn
	Removal Removal
	// Firmware is the device firmware page's batch (firmware.Runner), Groups the system's heating
	// groups (sysapi.Client); nil: their routes answer 503.
	Firmware Firmware
	Groups   Groups
	// Refs answers what Logic itself keeps about the devices - its device helpers and the
	// system variables assigned to a channel - from its own stores (httpapi.DeviceRefs); nil:
	// the route answers empty lists.
	Refs Refs
	// Ping is the heartbeat of the page's event stream; 15 s by default.
	Ping time.Duration
	// Log takes what the service's log should say (nil: nothing).
	Log func(format string, args ...any)
}

// Devices is what the API answers the devices from (model.Model).
type Devices interface {
	View(ctx context.Context) model.View
	Device(ctx context.Context, id string) (model.Device, bool)
	Subscribe() (<-chan int64, func())
	Revision() int64
}

// Refs answers Logic's own references to the devices, as the page shows them (a JSON value).
type Refs interface {
	DeviceRefs() any
}

// Images fetches a picture of the system's catalogue.
type Images interface {
	Image(ctx context.Context, rel string) (*http.Response, error)
}

// Server serves the routes.
type Server struct {
	o Options
	// closing ends the event streams when the daemon stops (Close)
	closing   chan struct{}
	closeOnce sync.Once
}

type server = Server

// New builds the API.
func New(o Options) *Server {
	if o.Log == nil {
		o.Log = func(string, ...any) {}
	}
	return &Server{o: o, closing: make(chan struct{})}
}

// Close ends the page's event streams, so that the daemon's server can stop without waiting for
// them (http.Server.RegisterOnShutdown); a second call does nothing.
func (s *Server) Close() {
	s.closeOnce.Do(func() { close(s.closing) })
}

// Mount adds the API's routes to mux, each through handle (Logic's administer guard: managing
// devices needs an administrator, as teaching in and deleting need "administer" on the system).
func (s *Server) Mount(mux *http.ServeMux, handle func(mux *http.ServeMux, pattern string, h http.HandlerFunc)) {
	h := func(pattern string, f http.HandlerFunc) { handle(mux, pattern, f) }
	h("GET /api/v1/devices/view", s.devices)
	h("GET /api/v1/devices/events", s.events)
	h("GET /api/v1/devices/refs", s.refs)
	h("POST /api/v1/devices/inbox", s.inboxDone)
	h("POST /api/v1/devices/assign", s.assign)
	h("POST /api/v1/devices/undo/{id}", s.undo)
	h("GET /api/v1/devices/{iface}/{address}", s.device)
	h("POST /api/v1/devices/{iface}/{address}/test", s.test)
	h("GET /api/v1/devices/{iface}/{address}/settings", s.settingsRead)
	h("PUT /api/v1/devices/{iface}/{address}/settings", s.settingsSave)
	h("GET /api/v1/devices/{iface}/{address}/radio", s.radio)
	h("GET /api/v1/devices/{iface}/{address}/channels/{index}/calibration", s.calibrationResult)
	h("POST /api/v1/devices/{iface}/{address}/channels/{index}/calibration", s.calibrate)
	h("GET /api/v1/devices/{iface}/{address}/delete", s.deleteImpact)
	h("POST /api/v1/devices/{iface}/{address}/delete", s.deleteDevice)
	h("DELETE /api/v1/devices/{iface}/{address}/delete", s.deleteAbort)
	h("GET /api/v1/devices/{iface}/{address}/replace", s.replaceable)
	h("POST /api/v1/devices/{iface}/{address}/replace", s.replace)
	h("GET /api/v1/teach-in", s.teachInStatus)
	h("DELETE /api/v1/teach-in", s.teachInClose)
	h("POST /api/v1/teach-in/{section}/{action}", s.teachInSection)
	h("POST /api/v1/teach-in/codes", s.teachInCode)
	h("DELETE /api/v1/teach-in/codes/{sgtin}", s.teachInCodeRemove)
	h("POST /api/v1/teach-in/temp-key", s.teachInTempKey)
	h("POST /api/v1/teach-in/serial", s.teachInSerial)
	h("POST /api/v1/teach-in/search", s.teachInSearch)
	h("GET /api/v1/firmware", s.firmwareStatus)
	h("POST /api/v1/firmware/update", s.firmwareUpdate)
	h("DELETE /api/v1/firmware/update", s.firmwareCancel)
	h("GET /api/v1/groups", s.group(verb(http.MethodGet), groupList, false))
	h("GET /api/v1/groups/types", s.group(verb(http.MethodGet), groupTypes, false))
	h("GET /api/v1/groups/{id}", s.group(verb(http.MethodGet), groupID, false))
	h("POST /api/v1/groups", s.group(verb(http.MethodPost), groupList, true))
	h("PUT /api/v1/groups/{id}", s.group(verb(http.MethodPut), groupID, true))
	h("DELETE /api/v1/groups/{id}", s.group(verb(http.MethodDelete), groupID, false))
	h("POST /api/v1/taxonomy/{enum}", s.nodeCreate)
	h("PATCH /api/v1/taxonomy/{enum}/{path...}", s.nodeRename)
	h("DELETE /api/v1/taxonomy/{enum}/{path...}", s.nodeDelete)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// devices is the model: every device of every interface, the interfaces, rooms and functions.
func (s *server) devices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	writeJSON(w, s.o.Model.View(ctx))
}

// refs is what Logic keeps about the devices: {"helpers": […], "variables": […]}.
func (s *server) refs(w http.ResponseWriter, r *http.Request) {
	if s.o.Refs == nil {
		writeJSON(w, map[string]any{"helpers": []any{}, "variables": []any{}})
		return
	}
	writeJSON(w, s.o.Refs.DeviceRefs())
}

// device is one device by its key (<interface>/<address>).
func (s *server) device(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	id := r.PathValue("iface") + "/" + r.PathValue("address")
	d, ok := s.o.Model.Device(ctx, id)
	if !ok {
		addonkit.WriteError(w, http.StatusNotFound, "not-found", "the system has no device "+id)
		return
	}
	writeJSON(w, d)
}

// events is the page's event stream: a "devices" message with the model's revision after every
// change (the page then loads the list again), at once on connecting, and a ping comment while
// nothing happens.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		addonkit.WriteError(w, http.StatusInternalServerError, "stream", "no streaming")
		return
	}
	ch, cancel := s.o.Model.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	send := func(rev int64) {
		fmt.Fprintf(w, "event: devices\ndata: {\"revision\":%d}\n\n", rev)
		fl.Flush()
	}
	send(s.o.Model.Revision())
	ping := s.o.Ping
	if ping == 0 {
		ping = 15 * time.Second
	}
	t := time.NewTicker(ping)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.closing:
			return
		case rev := <-ch:
			send(rev)
		case <-t.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// Image hands a device picture of the system on (img/50/…, img/250/…; Logic's page mux serves
// it at GET /img/{size}/{file}): the page asks the addon, so it works wherever the addon's page
// is served.
func (s *Server) Image(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("size") + "/" + r.PathValue("file")
	if s.o.Images == nil || !devdb.ValidImage(rel) {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	res, err := s.o.Images.Image(ctx, rel)
	if err != nil {
		http.Error(w, "the system's picture could not be read", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		http.NotFound(w, r)
		return
	}
	if ct := res.Header.Get("Content-Type"); strings.HasPrefix(ct, "image/") {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = io.Copy(w, io.LimitReader(res.Body, 4<<20))
}
