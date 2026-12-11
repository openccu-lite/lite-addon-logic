package fakesys

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Meta is the fake system's metadata store: occulited's meta API (docs/meta-api.md) as far as
// the addon uses it - the snapshot, an object's read, PATCH and DELETE, objects:bulk (one
// revision, all or nothing), the nodes of an enum (create, rename, delete with
// ?members=detach) and the change stream with ?since. The kit's fakelite has only PATCH; the
// Posteingang's undo deletes and the rooms editor writes nodes.
type Meta struct {
	mu      sync.Mutex
	rev     int64
	objects map[string]*MetaObject
	enums   map[string]*MetaEnum
	events  []metaEvent
	wake    chan struct{}
	// Writes are the mutations received, "<METHOD> <path> <body>", oldest first.
	Writes []string
}

// MetaObject is an object of the store.
type MetaObject struct {
	Name  string                     `json:"name"`
	Enums []string                   `json:"enums,omitempty"`
	Meta  map[string]json.RawMessage `json:"meta,omitempty"`
}

// MetaNode is a node of an enum's tree.
type MetaNode struct {
	ID       string            `json:"id"`
	Name     map[string]string `json:"name"`
	Icon     string            `json:"icon,omitempty"`
	Children []*MetaNode       `json:"children,omitempty"`
}

// MetaEnum is a taxonomy.
type MetaEnum struct {
	Name map[string]string `json:"name"`
	Tree []*MetaNode       `json:"tree"`
}

type metaEvent struct {
	Revision int64  `json:"revision"`
	Kind     string `json:"kind"`
	Ref      string `json:"ref,omitempty"`
	Enum     string `json:"enum,omitempty"`
	Path     string `json:"path,omitempty"`
	Value    any    `json:"value,omitempty"`
}

// NewMeta makes an empty store.
func NewMeta() *Meta {
	return &Meta{objects: map[string]*MetaObject{}, enums: map[string]*MetaEnum{}, wake: make(chan struct{})}
}

// SetEnum puts an enum with its tree (a seed: no event).
func (m *Meta) SetEnum(id string, e *MetaEnum) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.enums[id] = e
}

// SetObject puts an object (name and memberships) as a write of its own revision.
func (m *Meta) SetObject(ref, name string, enums ...string) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	o := &MetaObject{Name: name, Enums: append([]string(nil), enums...)}
	m.objects[ref] = o
	return m.commit([]metaEvent{{Kind: "object.updated", Ref: ref, Value: o}})
}

// DeleteObject removes an object as a write of its own revision; one that does not exist is no write.
func (m *Meta) DeleteObject(ref string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.objects[ref] == nil {
		return
	}
	delete(m.objects, ref)
	m.commit([]metaEvent{{Kind: "object.deleted", Ref: ref}})
}

// MoveObjects moves the objects of a device and its channels from one address to another in one
// revision (occulited's move on replaceDevice: the old fields win, the old objects go); from and
// to are refs without the channel suffix ("BidCos-RF.ABC0000001").
func (m *Meta) MoveObjects(from, to string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var evs []metaEvent
	refs := make([]string, 0)
	for ref := range m.objects {
		if ref == from || strings.HasPrefix(ref, from+":") {
			refs = append(refs, ref)
		}
	}
	sort.Strings(refs)
	for _, ref := range refs {
		target := to + strings.TrimPrefix(ref, from)
		o := m.objects[ref]
		delete(m.objects, ref)
		m.objects[target] = o
		evs = append(evs, metaEvent{Kind: "object.updated", Ref: target, Value: o}, metaEvent{Kind: "object.deleted", Ref: ref})
	}
	if len(evs) > 0 {
		m.commit(evs)
	}
}

// Object answers an object (a copy) and whether it exists.
func (m *Meta) Object(ref string) (MetaObject, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.objects[ref]
	if !ok {
		return MetaObject{}, false
	}
	return *o.clone(), true
}

// Revision answers the store's revision.
func (m *Meta) Revision() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rev
}

func (o *MetaObject) clone() *MetaObject {
	c := &MetaObject{Name: o.Name, Enums: append([]string(nil), o.Enums...)}
	if o.Meta != nil {
		c.Meta = map[string]json.RawMessage{}
		for k, v := range o.Meta {
			c.Meta[k] = v
		}
	}
	return c
}

// commit stamps the events with a new revision and wakes the streams; the caller holds mu.
func (m *Meta) commit(evs []metaEvent) int64 {
	m.rev++
	for i := range evs {
		evs[i].Revision = m.rev
	}
	m.events = append(m.events, evs...)
	if n := len(m.events); n > 1000 {
		m.events = append([]metaEvent(nil), m.events[n-1000:]...)
	}
	close(m.wake)
	m.wake = make(chan struct{})
	return m.rev
}

type metaErr struct {
	status int
	code   string
	msg    string
}

func (e *metaErr) Error() string { return e.code + ": " + e.msg }

func errMeta(status int, code, format string, args ...any) *metaErr {
	return &metaErr{status: status, code: code, msg: fmt.Sprintf(format, args...)}
}

// register puts the store's routes on mux, each behind auth.
func (m *Meta) register(mux *http.ServeMux, auth func(http.HandlerFunc) http.HandlerFunc) {
	const p = "/api/meta/v1"
	mux.HandleFunc("GET "+p+"/snapshot", auth(m.snapshot))
	mux.HandleFunc("GET "+p+"/objects/{ref}", auth(m.getObject))
	mux.HandleFunc("PATCH "+p+"/objects/{ref}", auth(m.write(m.patchObject)))
	mux.HandleFunc("DELETE "+p+"/objects/{ref}", auth(m.write(m.deleteObject)))
	mux.HandleFunc("POST "+p+"/objects:bulk", auth(m.write(m.bulk)))
	mux.HandleFunc("POST "+p+"/enums/{enum}/nodes", auth(m.write(m.createNode)))
	mux.HandleFunc("PATCH "+p+"/enums/{enum}/nodes/{path...}", auth(m.write(m.updateNode)))
	mux.HandleFunc("DELETE "+p+"/enums/{enum}/nodes/{path...}", auth(m.write(m.deleteNode)))
	mux.HandleFunc("GET "+p+"/events/sse", auth(m.stream))
}

func (m *Meta) snapshot(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	b, _ := json.Marshal(map[string]any{"format": 1, "revision": m.rev, "objects": m.objects, "enums": m.enums})
	m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func (m *Meta) getObject(w http.ResponseWriter, r *http.Request) {
	o, ok := m.Object(r.PathValue("ref"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown-object", "message": "no such object"})
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// write runs a mutation under the lock: it answers the events of the change (none: 304) or an
// error, and the store commits them as one revision.
func (m *Meta) write(f func(r *http.Request, body []byte) ([]metaEvent, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(io.LimitReader(r.Body, 1<<20))
		}
		m.mu.Lock()
		m.Writes = append(m.Writes, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		evs, err := f(r, body)
		if err != nil {
			m.mu.Unlock()
			e, ok := err.(*metaErr)
			if !ok {
				e = errMeta(http.StatusUnprocessableEntity, "invalid-body", "%v", err)
			}
			writeJSON(w, e.status, map[string]string{"error": e.code, "message": e.msg})
			return
		}
		status := http.StatusOK
		if len(evs) == 0 {
			rev := m.rev
			m.mu.Unlock()
			w.Header().Set("ETag", strconv.FormatInt(rev, 10))
			writeJSON(w, http.StatusNotModified, map[string]any{"revision": rev})
			return
		}
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/nodes") {
			status = http.StatusCreated
		}
		rev := m.commit(evs)
		m.mu.Unlock()
		w.Header().Set("ETag", strconv.FormatInt(rev, 10))
		writeJSON(w, status, map[string]any{"revision": rev})
	}
}

// --- objects ---

type objectPatch struct {
	Name  *string                     `json:"name"`
	Enums *[]string                   `json:"enums"`
	Meta  map[string]*json.RawMessage `json:"meta"`
}

// apply answers the object after p (a new one when o is nil) and whether it changed; the caller
// holds mu.
func (m *Meta) apply(ref string, o *MetaObject, p objectPatch) (*MetaObject, bool, error) {
	if o == nil {
		if p.Name == nil {
			return nil, false, errMeta(422, "invalid-name", "creating %q needs a name", ref)
		}
		o = &MetaObject{}
	}
	n := o.clone()
	if p.Name != nil {
		name := strings.TrimSpace(*p.Name)
		if name == "" {
			return nil, false, errMeta(422, "invalid-name", "name must not be empty")
		}
		n.Name = name
	}
	if p.Enums != nil {
		seen := map[string]bool{}
		n.Enums = nil
		for _, path := range *p.Enums {
			if !m.exists(path) {
				return nil, false, errMeta(422, "unknown-path", "path %q does not exist", path)
			}
			if !seen[path] {
				seen[path] = true
				n.Enums = append(n.Enums, path)
			}
		}
	}
	for ns, v := range p.Meta {
		if n.Meta == nil {
			n.Meta = map[string]json.RawMessage{}
		}
		if v == nil || string(*v) == "null" {
			delete(n.Meta, ns)
		} else {
			n.Meta[ns] = *v
		}
	}
	if len(n.Meta) == 0 {
		n.Meta = nil
	}
	a, _ := json.Marshal(o)
	b, _ := json.Marshal(n)
	return n, string(a) != string(b) || m.objects[ref] == nil, nil
}

func (m *Meta) patchObject(r *http.Request, body []byte) ([]metaEvent, error) {
	var p objectPatch
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	ref := r.PathValue("ref")
	o, changed, err := m.apply(ref, m.objects[ref], p)
	if err != nil || !changed {
		return nil, err
	}
	m.objects[ref] = o
	return []metaEvent{{Kind: "object.updated", Ref: ref, Value: o}}, nil
}

func (m *Meta) deleteObject(r *http.Request, _ []byte) ([]metaEvent, error) {
	ref := r.PathValue("ref")
	if m.objects[ref] == nil {
		return nil, errMeta(404, "unknown-object", "object %q does not exist", ref)
	}
	delete(m.objects, ref)
	return []metaEvent{{Kind: "object.deleted", Ref: ref}}, nil
}

func (m *Meta) bulk(_ *http.Request, body []byte) ([]metaEvent, error) {
	var b struct {
		Set    map[string]objectPatch `json:"set"`
		Delete []string               `json:"delete"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		return nil, err
	}
	refs := make([]string, 0, len(b.Set))
	for ref := range b.Set {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	next := map[string]*MetaObject{}
	var evs []metaEvent
	for _, ref := range refs {
		o, changed, err := m.apply(ref, m.objects[ref], b.Set[ref])
		if err != nil {
			return nil, err
		}
		if changed {
			next[ref] = o
			evs = append(evs, metaEvent{Kind: "object.updated", Ref: ref, Value: o})
		}
	}
	for ref, o := range next {
		m.objects[ref] = o
	}
	for _, ref := range b.Delete {
		if m.objects[ref] != nil {
			delete(m.objects, ref)
			evs = append(evs, metaEvent{Kind: "object.deleted", Ref: ref})
		}
	}
	return evs, nil
}

// --- enums and nodes ---

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// find answers the list a node lives in and its index there, by the path below the enum.
func find(list *[]*MetaNode, ids []string) (*[]*MetaNode, int) {
	for i, n := range *list {
		if n.ID != ids[0] {
			continue
		}
		if len(ids) == 1 {
			return list, i
		}
		return find(&n.Children, ids[1:])
	}
	return nil, -1
}

// exists says whether an enum path ("room/og/bad") names a node; the caller holds mu.
func (m *Meta) exists(path string) bool {
	parts := strings.Split(path, "/")
	e := m.enums[parts[0]]
	if e == nil || len(parts) < 2 {
		return false
	}
	_, i := find(&e.Tree, parts[1:])
	return i >= 0
}

func (m *Meta) node(r *http.Request) (*MetaEnum, *[]*MetaNode, int, error) {
	e := m.enums[r.PathValue("enum")]
	if e == nil {
		return nil, nil, -1, errMeta(404, "unknown-enum", "no enum %q", r.PathValue("enum"))
	}
	list, i := find(&e.Tree, strings.Split(r.PathValue("path"), "/"))
	if i < 0 {
		return nil, nil, -1, errMeta(404, "unknown-path", "no node %q", r.PathValue("path"))
	}
	return e, list, i, nil
}

func validName(name map[string]string) error {
	if strings.TrimSpace(name["en"]) == "" && strings.TrimSpace(name["de"]) == "" {
		return errMeta(422, "invalid-name", "a node needs a name")
	}
	return nil
}

func (m *Meta) createNode(r *http.Request, body []byte) ([]metaEvent, error) {
	var b struct {
		Parent   *string           `json:"parent"`
		ID       string            `json:"id"`
		Name     map[string]string `json:"name"`
		Position *int              `json:"position"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		return nil, err
	}
	enum := r.PathValue("enum")
	e := m.enums[enum]
	if e == nil {
		return nil, errMeta(404, "unknown-enum", "no enum %q", enum)
	}
	if !validID.MatchString(b.ID) {
		return nil, errMeta(422, "invalid-id", "id %q is not valid", b.ID)
	}
	if err := validName(b.Name); err != nil {
		return nil, err
	}
	list := &e.Tree
	path := enum
	if b.Parent != nil && *b.Parent != "" {
		pl, i := find(&e.Tree, strings.Split(strings.TrimPrefix(*b.Parent, enum+"/"), "/"))
		if i < 0 {
			return nil, errMeta(404, "unknown-path", "no parent %q", *b.Parent)
		}
		list = &(*pl)[i].Children
		path = *b.Parent
	}
	if slices.ContainsFunc(*list, func(n *MetaNode) bool { return n.ID == b.ID }) {
		return nil, errMeta(409, "duplicate-id", "a node %q exists", b.ID)
	}
	n := &MetaNode{ID: b.ID, Name: b.Name}
	if b.Position != nil && *b.Position >= 0 && *b.Position < len(*list) {
		*list = slices.Insert(*list, *b.Position, n)
	} else {
		*list = append(*list, n)
	}
	return []metaEvent{{Kind: "node.created", Enum: enum, Path: path + "/" + b.ID, Value: n}}, nil
}

func (m *Meta) updateNode(r *http.Request, body []byte) ([]metaEvent, error) {
	var b struct {
		Name map[string]string `json:"name"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		return nil, err
	}
	_, list, i, err := m.node(r)
	if err != nil {
		return nil, err
	}
	if b.Name == nil {
		return nil, nil
	}
	if err := validName(b.Name); err != nil {
		return nil, err
	}
	n := (*list)[i]
	if fmt.Sprint(n.Name) == fmt.Sprint(b.Name) {
		return nil, nil
	}
	n.Name = b.Name
	return []metaEvent{{Kind: "node.updated", Enum: r.PathValue("enum"), Path: r.PathValue("enum") + "/" + r.PathValue("path"), Value: n}}, nil
}

func (m *Meta) deleteNode(r *http.Request, _ []byte) ([]metaEvent, error) {
	_, list, i, err := m.node(r)
	if err != nil {
		return nil, err
	}
	root := r.PathValue("enum") + "/" + r.PathValue("path")
	inside := func(p string) bool { return p == root || strings.HasPrefix(p, root+"/") }
	var members []string
	for ref, o := range m.objects {
		if slices.ContainsFunc(o.Enums, inside) {
			members = append(members, ref)
		}
	}
	sort.Strings(members)
	if len(members) > 0 && r.URL.Query().Get("members") != "detach" {
		return nil, errMeta(409, "has-members", "the node has members: %s", strings.Join(members, ", "))
	}
	var evs []metaEvent
	for _, ref := range members {
		o := m.objects[ref].clone()
		o.Enums = slices.DeleteFunc(o.Enums, inside)
		m.objects[ref] = o
		evs = append(evs, metaEvent{Kind: "object.updated", Ref: ref, Value: o})
	}
	*list = slices.Delete(*list, i, i+1)
	return append(evs, metaEvent{Kind: "node.deleted", Enum: r.PathValue("enum"), Path: root}), nil
}

// --- the change stream ---

func (m *Meta) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": connected\n\n")
	fl.Flush()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		m.mu.Lock()
		var out []metaEvent
		for _, e := range m.events {
			if e.Revision > since {
				out = append(out, e)
			}
		}
		if len(out) > 0 {
			since = out[len(out)-1].Revision
		}
		wake := m.wake
		m.mu.Unlock()
		for _, e := range out {
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		fl.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-wake:
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		}
	}
}
