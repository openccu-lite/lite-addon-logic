package fakesys

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The system's heating groups (occulited's docs/system-api.md, "Heating groups"): the real one
// drives hmipserver's group pages; the fake one keeps the groups itself, adds and removes the
// group device on the simulator's VirtualDevices and names it and its channels in the metadata
// as the real one does ("<name> INT000000N[:n]"). Which devices a group type takes is the fake's
// guess by device type (the real list is hmipserver's).

type fakeGroup struct {
	ID      int
	Name    string
	Type    string
	Device  string
	Members []string
	Forbid  bool
}

type groupsFake struct {
	mu   sync.Mutex
	list []*fakeGroup
}

// groupTypes are the editor's types with the device types they take.
var groupTypes = []struct {
	id, label string
	iface     string
	takes     *regexp.Regexp
}{
	{"HomeMatic.heating", "Heating_Control", "BidCos-RF", regexp.MustCompile(`^HM-(CC-RT-DN|CC-TC|TC-IT-WM-W-EU|CC-VD)`)},
	{"hmip.heating.group", "HmIP-Heizungssteuerung", "HmIP-RF", regexp.MustCompile(`(?i)^HmIP-(eTRV|WTH|STH|BWTH|FAL|WGT|HEATING)`)},
}

type member struct {
	ID     string `json:"id"`
	Serial string `json:"serial"`
	Type   string `json:"type"`
}

// SeedGroup puts a group whose device already exists (a seed: no device is added).
func (s *System) SeedGroup(name, typ, device string, members ...string) {
	s.groups.mu.Lock()
	defer s.groups.mu.Unlock()
	s.groups.list = append(s.groups.list, &fakeGroup{ID: len(s.groups.list) + 1, Name: name, Type: typ, Device: device, Members: members})
}

// candidates are the devices of a type's interface that the type takes.
func (s *System) candidates(ctx context.Context, typ string) []member {
	var out []member
	for _, gt := range groupTypes {
		if gt.id != typ {
			continue
		}
		raw, rerr := s.Call(ctx, gt.iface, "listDevices")
		if rerr != nil {
			return nil
		}
		var list []map[string]any
		_ = json.Unmarshal(raw, &list)
		for _, d := range list {
			a, _ := d["ADDRESS"].(string)
			t, _ := d["TYPE"].(string)
			if p, _ := d["PARENT"].(string); p == "" && gt.takes.MatchString(t) {
				out = append(out, member{ID: a, Serial: a, Type: t})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// assignable are a type's devices in no group (but g's own members).
func (s *System) assignable(ctx context.Context, typ string, g *fakeGroup) []member {
	in := map[string]bool{}
	s.groups.mu.Lock()
	for _, o := range s.groups.list {
		if o != g {
			for _, m := range o.Members {
				in[m] = true
			}
		}
	}
	s.groups.mu.Unlock()
	out := []member{}
	for _, m := range s.candidates(ctx, typ) {
		if !in[m.ID] {
			out = append(out, m)
		}
	}
	return out
}

var groupIDRe = regexp.MustCompile(`^[0-9]{1,9}$`)

// findGroup is occulited's groupID and groupKnown: 400 for an id that is no number, 404 for one
// hmipserver does not list; false when it answered.
func (s *System) findGroup(w http.ResponseWriter, r *http.Request) (*fakeGroup, bool) {
	if !groupIDRe.MatchString(r.PathValue("id")) {
		groupError(w, http.StatusBadRequest, "invalid", "the group id is a number")
		return nil, false
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	s.groups.mu.Lock()
	defer s.groups.mu.Unlock()
	for _, g := range s.groups.list {
		if g.ID == id {
			return g, true
		}
	}
	groupError(w, http.StatusNotFound, "unknown-group", fmt.Sprintf("there is no group %d", id))
	return nil, false
}

// unsupported answers 501 on a system without the groups' API (Options.NoGroups).
func (s *System) unsupported(w http.ResponseWriter) bool {
	if s.o.NoGroups {
		groupError(w, http.StatusNotImplemented, "unsupported", "heating groups are not available on this system")
	}
	return s.o.NoGroups
}

func (s *System) groupView(ctx context.Context, g *fakeGroup) map[string]any {
	all := s.assignable(ctx, g.Type, g)
	byID := map[string]member{}
	for _, m := range all {
		byID[m.ID] = m
	}
	s.groups.mu.Lock()
	members := []member{}
	for _, id := range g.Members {
		m, ok := byID[id]
		if !ok {
			m = member{ID: id, Serial: id}
		}
		members = append(members, m)
	}
	v := map[string]any{"id": g.ID, "name": g.Name, "type": g.Type, "device": g.Device, "ref": "VirtualDevices." + g.Device,
		"device_name": g.Name + " " + g.Device, "forbid_single_operation": g.Forbid, "members": members}
	s.groups.mu.Unlock()
	types := []map[string]string{}
	for _, gt := range groupTypes {
		types = append(types, map[string]string{"id": gt.id, "label": gt.label})
	}
	v["assignable"], v["leftover"], v["types"] = all, []member{}, types
	return v
}

func groupError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

func (s *System) listGroups(w http.ResponseWriter, _ *http.Request) {
	if s.unsupported(w) {
		return
	}
	s.groups.mu.Lock()
	defer s.groups.mu.Unlock()
	out := []map[string]any{}
	for _, g := range s.groups.list {
		label := g.Type
		for _, gt := range groupTypes {
			if gt.id == g.Type {
				label = gt.label
			}
		}
		out = append(out, map[string]any{"id": g.ID, "name": g.Name, "type": g.Type, "type_label": label, "device": g.Device, "ref": "VirtualDevices." + g.Device})
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": out, "devices_to_configure": []member{}})
}

func (s *System) listGroupTypes(w http.ResponseWriter, r *http.Request) {
	if s.unsupported(w) {
		return
	}
	out := []map[string]any{}
	for _, gt := range groupTypes {
		out = append(out, map[string]any{"id": gt.id, "label": gt.label, "assignable": s.assignable(r.Context(), gt.id, nil), "leftover": []member{}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"types": out})
}

func (s *System) getGroup(w http.ResponseWriter, r *http.Request) {
	if s.unsupported(w) {
		return
	}
	g, ok := s.findGroup(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.groupView(r.Context(), g))
}

// groupBody is occulited's: name, type, members, and forbid_single_operation (nil: as it is).
type groupBody struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Members []string `json:"members"`
	Forbid  *bool    `json:"forbid_single_operation"`
}

var groupNameRe = regexp.MustCompile(`^[^\x00-\x1f]{1,64}$`)

// check is occulited's groupBody.check: the shape only - a name of 1 to 64 characters on one
// line, a type, member ids as hmipserver gives them. Whether the type and the members fit is
// hmipserver's to say, on the save.
func (b groupBody) check() string {
	if !groupNameRe.MatchString(strings.TrimSpace(b.Name)) {
		return "name: 1 to 64 characters on one line"
	}
	if b.Type == "" {
		return "type: the group type, e.g. HomeMatic.heating"
	}
	for _, m := range b.Members {
		if m == "" || len(m) > 64 || strings.ContainsAny(m, "\r\n\"") {
			return "members: hmipserver's device ids, as GET /groups/types lists them"
		}
	}
	return ""
}

// readGroupBody reads the body; false after 422 invalid-body.
func readGroupBody(w http.ResponseWriter, r *http.Request, b *groupBody) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(b); err != nil {
		groupError(w, http.StatusUnprocessableEntity, "invalid-body", err.Error())
		return false
	}
	return true
}

// refused is what hmipserver's save refuses: a member the type does not take or another group
// holds ("" when it takes them all).
func (s *System) refused(ctx context.Context, typ string, members []string, g *fakeGroup) string {
	ok := map[string]bool{}
	for _, m := range s.assignable(ctx, typ, g) {
		ok[m.ID] = true
	}
	for _, m := range members {
		if !ok[m] {
			return "hmipserver did not take the member " + m
		}
	}
	return ""
}

// nameGroup writes the names of the group device and its channels where they still have the
// generated one of old ("" for a new group).
func (s *System) nameGroup(g *fakeGroup, old string) {
	for _, ref := range HeatingRefs(g.Device) {
		o, ok := s.Meta.Object("VirtualDevices." + ref)
		if !ok || o.Name == "" || (old != "" && o.Name == old+" "+ref) {
			s.Meta.SetObject("VirtualDevices."+ref, g.Name+" "+ref, o.Enums...)
		}
	}
}

// answer is occulited's groupsAnswer: the group as it stands, and the devices whose
// configuration is pending - the fake's guess: the members this save added.
func (s *System) answerGroup(w http.ResponseWriter, r *http.Request, g *fakeGroup, before []string) {
	v := s.groupView(r.Context(), g)
	had := map[string]bool{}
	for _, m := range before {
		had[m] = true
	}
	pending := []member{}
	for _, m := range v["members"].([]member) {
		if !had[m.ID] {
			pending = append(pending, m)
		}
	}
	v["devices_to_configure"] = pending
	writeJSON(w, http.StatusOK, v)
}

func typeKnown(id string) bool {
	for _, gt := range groupTypes {
		if gt.id == id {
			return true
		}
	}
	return false
}

func typeIDs() string {
	var ids []string
	for _, gt := range groupTypes {
		ids = append(ids, gt.id)
	}
	return strings.Join(ids, ", ")
}

// createGroup is occulited's POST /groups: the body's shape, then the type hmipserver offers,
// then the save - a save hmipserver refuses leaves no group behind (occulited deletes the half
// made one).
func (s *System) createGroup(w http.ResponseWriter, r *http.Request) {
	if s.unsupported(w) {
		return
	}
	var b groupBody
	if !readGroupBody(w, r, &b) {
		return
	}
	if msg := b.check(); msg != "" {
		groupError(w, http.StatusUnprocessableEntity, "invalid", msg)
		return
	}
	if !typeKnown(b.Type) {
		groupError(w, http.StatusUnprocessableEntity, "invalid", "type: not one hmipserver offers: "+typeIDs())
		return
	}
	if msg := s.refused(r.Context(), b.Type, b.Members, nil); msg != "" {
		groupError(w, http.StatusBadGateway, "hmipserver", msg)
		return
	}
	if b.Members == nil {
		b.Members = []string{}
	}
	s.groups.mu.Lock()
	id := 0
	for _, g := range s.groups.list {
		id = max(id, g.ID)
	}
	g := &fakeGroup{ID: id + 1, Name: strings.TrimSpace(b.Name), Type: b.Type, Device: fmt.Sprintf("INT%07d", id+1), Members: b.Members, Forbid: b.Forbid != nil && *b.Forbid}
	s.groups.list = append(s.groups.list, g)
	s.groups.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, err := s.o.Sim.Scenario(ctx, "addDevice", append([]any{"virtual"}, HeatingGroup(g.Device)...)...); err != nil {
		s.dropGroup(g)
		groupError(w, http.StatusBadGateway, "hmipserver", err.Error())
		return
	}
	s.nameGroup(g, "")
	s.answerGroup(w, r, g, nil)
}

func (s *System) dropGroup(g *fakeGroup) {
	s.groups.mu.Lock()
	defer s.groups.mu.Unlock()
	for i, o := range s.groups.list {
		if o == g {
			s.groups.list = append(s.groups.list[:i], s.groups.list[i+1:]...)
			return
		}
	}
}

// updateGroup is occulited's PUT /groups/{id}: what the body leaves out stays (an empty name or
// type, no members), the shape is checked on the result, a save hmipserver refuses leaves the
// group unchanged, and the names follow a rename only.
func (s *System) updateGroup(w http.ResponseWriter, r *http.Request) {
	if s.unsupported(w) {
		return
	}
	if !groupIDRe.MatchString(r.PathValue("id")) {
		groupError(w, http.StatusBadRequest, "invalid", "the group id is a number")
		return
	}
	var b groupBody
	if !readGroupBody(w, r, &b) {
		return
	}
	g, ok := s.findGroup(w, r)
	if !ok {
		return
	}
	s.groups.mu.Lock()
	old, before := g.Name, append([]string(nil), g.Members...)
	if b.Name == "" {
		b.Name = g.Name
	}
	if b.Type == "" {
		b.Type = g.Type
	}
	if b.Members == nil {
		b.Members = append([]string{}, g.Members...)
	}
	s.groups.mu.Unlock()
	if msg := b.check(); msg != "" {
		groupError(w, http.StatusUnprocessableEntity, "invalid", msg)
		return
	}
	if !typeKnown(b.Type) {
		groupError(w, http.StatusBadGateway, "hmipserver", "hmipserver did not take the type "+b.Type+"; the group is unchanged")
		return
	}
	if msg := s.refused(r.Context(), b.Type, b.Members, g); msg != "" {
		groupError(w, http.StatusBadGateway, "hmipserver", msg+"; the group is unchanged")
		return
	}
	s.groups.mu.Lock()
	g.Name, g.Type, g.Members = strings.TrimSpace(b.Name), b.Type, b.Members
	if b.Forbid != nil {
		g.Forbid = *b.Forbid
	}
	s.groups.mu.Unlock()
	if g.Name != old {
		s.nameGroup(g, old)
	}
	s.answerGroup(w, r, g, before)
}

func (s *System) deleteGroup(w http.ResponseWriter, r *http.Request) {
	if s.unsupported(w) {
		return
	}
	g, ok := s.findGroup(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, err := s.o.Sim.Scenario(ctx, "removeDevice", "virtual", g.Device); err != nil {
		groupError(w, http.StatusBadGateway, "hmipserver", err.Error())
		return
	}
	s.dropGroup(g)
	for _, ref := range HeatingRefs(g.Device) {
		s.Meta.DeleteObject("VirtualDevices." + ref)
	}
	former := []member{}
	for _, m := range g.Members {
		former = append(former, member{ID: m, Serial: m})
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": g.ID, "former_members": former})
}
