// Package taxonomy is the small editor of rooms and functions (decision D-9, the WebUI's "Räume"
// and "Gewerke"): a node of the metadata's enum "room" or "function" is created, renamed or
// deleted through occulited's metadata API with the addon's meta:write, each write undoable from
// the notice that confirms it. A node is created at the root with an id made of its name
// ("Küche" → "kueche"); renaming changes the name, never the id; deleting takes the node and its
// subtree off every device and channel in the same revision, and its undo puts them back.
package taxonomy

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/metawrite"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/undo"
)

// Writer is the metadata's write (metawrite.Client).
type Writer interface {
	Bulk(ctx context.Context, set map[string]metawrite.Patch, del []string) (int64, error)
	CreateNode(ctx context.Context, enum, parent, id string, name map[string]string, position int) (int64, error)
	RenameNode(ctx context.Context, enum, path string, name map[string]string) (int64, error)
	DeleteNode(ctx context.Context, enum, path string, detach bool) (int64, error)
}

// Source answers the metadata as last read (model.Model).
type Source interface {
	Meta() *litesource.MetaSnapshot
}

var (
	// ErrEnum is an enum other than room and function.
	ErrEnum = errors.New("only rooms and functions are edited here")
	// ErrName is an empty name.
	ErrName = errors.New("a name is needed")
	// ErrUnknown is a node the metadata does not have.
	ErrUnknown = errors.New("no such room or function")
)

// Editor edits the rooms and functions.
type Editor struct {
	W Writer
	S Source
	U *undo.Store
}

func validEnum(enum string) bool { return enum == "room" || enum == "function" }

// Slug makes a node id of a name: lower case, umlauts transcribed, anything else a dash,
// at most 32 characters ("Küche" → "kueche", "Bad / WC" → "bad-wc").
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch r {
		case 'ä':
			b.WriteString("ae")
		case 'ö':
			b.WriteString("oe")
		case 'ü':
			b.WriteString("ue")
		case 'ß':
			b.WriteString("ss")
		default:
			if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
				b.WriteRune(r)
			} else {
				if b.Len() > 0 && !dash {
					b.WriteByte('-')
				}
				dash = true
				continue
			}
		}
		dash = false
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 28 {
		s = strings.Trim(s[:28], "-")
	}
	return s
}

// tree answers an enum's tree of the snapshot.
func tree(snap *litesource.MetaSnapshot, enum string) []litesource.MetaNode {
	if snap == nil {
		return nil
	}
	return snap.Enums[enum].Tree
}

// find answers a node by its path below the enum ("og/bad"), its parent's full path and its
// place among its siblings.
func find(list []litesource.MetaNode, enum string, ids []string) (*litesource.MetaNode, string, int) {
	parent := ""
	path := enum
	for i, id := range ids {
		at := slices.IndexFunc(list, func(n litesource.MetaNode) bool { return n.ID == id })
		if at < 0 {
			return nil, "", -1
		}
		if i == len(ids)-1 {
			return &list[at], parent, at
		}
		path += "/" + id
		parent = path
		list = list[at].Children
	}
	return nil, "", -1
}

// Create adds a node at the root of an enum, named name in both languages; it answers the
// revision, the node's path and the undo.
func (e *Editor) Create(ctx context.Context, enum, name string) (rev int64, path, undoID string, err error) {
	name = strings.TrimSpace(name)
	if !validEnum(enum) {
		return 0, "", "", ErrEnum
	}
	if name == "" {
		return 0, "", "", ErrName
	}
	base := Slug(name)
	if base == "" {
		base = enum
	}
	taken := map[string]bool{}
	for _, n := range tree(e.S.Meta(), enum) {
		taken[n.ID] = true
	}
	id := base
	for i := 2; taken[id]; i++ {
		id = base + "-" + strconv.Itoa(i)
	}
	rev, err = e.W.CreateNode(ctx, enum, "", id, map[string]string{"de": name, "en": name}, -1)
	if err != nil {
		return 0, "", "", err
	}
	undoID = e.U.Keep(func(ctx context.Context) (int64, error) { return e.W.DeleteNode(ctx, enum, id, true) })
	return rev, enum + "/" + id, undoID, nil
}

// Rename names a node anew in the page's language; another language that had the same name (or
// none) takes the new one too, one translated on its own keeps it.
func (e *Editor) Rename(ctx context.Context, path, name, lang string) (rev int64, undoID string, err error) {
	enum, below, node, _, _, err := e.node(path)
	if err != nil {
		return 0, "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, "", ErrName
	}
	if lang != "de" {
		lang = "en"
	}
	old := map[string]string{}
	for k, v := range node.Name {
		old[k] = v
	}
	next := map[string]string{}
	for k, v := range old {
		next[k] = v
	}
	for _, l := range []string{"de", "en"} {
		if l == lang || old[l] == "" || old[l] == old[lang] {
			next[l] = name
		}
	}
	rev, err = e.W.RenameNode(ctx, enum, below, next)
	if err != nil {
		return 0, "", err
	}
	undoID = e.U.Keep(func(ctx context.Context) (int64, error) { return e.W.RenameNode(ctx, enum, below, old) })
	return rev, undoID, nil
}

// node answers a node by its full path.
func (e *Editor) node(path string) (enum, below string, node *litesource.MetaNode, parent string, at int, err error) {
	enum, below, _ = strings.Cut(path, "/")
	if !validEnum(enum) {
		return "", "", nil, "", -1, ErrEnum
	}
	if below == "" {
		return "", "", nil, "", -1, ErrUnknown
	}
	node, parent, at = find(tree(e.S.Meta(), enum), enum, strings.Split(below, "/"))
	if node == nil {
		return "", "", nil, "", -1, ErrUnknown
	}
	return enum, below, node, parent, at, nil
}

// Delete removes a node and its subtree and takes them off every object; the undo creates them
// again (below the same parent, at the same place) and gives the objects their memberships back.
func (e *Editor) Delete(ctx context.Context, path string) (rev int64, undoID string, err error) {
	enum, below, node, parent, at, err := e.node(path)
	if err != nil {
		return 0, "", err
	}
	saved := *node
	inside := func(p string) bool { return p == path || strings.HasPrefix(p, path+"/") }
	members := map[string][]string{}
	if snap := e.S.Meta(); snap != nil {
		for ref, o := range snap.Objects {
			if slices.ContainsFunc(o.Enums, inside) {
				members[ref] = append([]string{}, o.Enums...)
			}
		}
	}
	rev, err = e.W.DeleteNode(ctx, enum, below, true)
	if err != nil {
		return 0, "", err
	}
	undoID = e.U.Keep(func(ctx context.Context) (int64, error) {
		var create func(parent string, n litesource.MetaNode, at int) (int64, error)
		create = func(parent string, n litesource.MetaNode, at int) (int64, error) {
			rev, err := e.W.CreateNode(ctx, enum, parent, n.ID, n.Name, at)
			if err != nil {
				return 0, err
			}
			p := enum + "/" + n.ID
			if parent != "" {
				p = parent + "/" + n.ID
			}
			for _, c := range n.Children {
				if rev, err = create(p, c, -1); err != nil {
					return 0, err
				}
			}
			return rev, nil
		}
		rev, err := create(parent, saved, at)
		if err != nil || len(members) == 0 {
			return rev, err
		}
		set := map[string]metawrite.Patch{}
		for ref, enums := range members {
			set[ref] = metawrite.Patch{Enums: &enums}
		}
		return e.W.Bulk(ctx, set, nil)
	})
	return rev, undoID, nil
}
