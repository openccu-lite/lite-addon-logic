package importer

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/openccu-lite/lite-addon-logic/internal/store"
)

// PlaceholderSerial is what a CCU3's and OpenCCU's database holds as its serial number: never a
// real one. Ledgers written until 1.0.0-beta.6 carry it.
const PlaceholderSerial = "12345678"

// KnownSerial is a ledger's serial number when it is one: the placeholder is none.
func KnownSerial(s string) string {
	if s == PlaceholderSerial {
		return ""
	}
	return s
}

// Origin is where an imported program or variable came from: the object's id in the CCU's ReGa
// database, and the serial number that CCU went by ("" when the import's source did not say).
type Origin struct {
	ID     int
	Serial string
}

// Origins are the origins of everything the tree's ledgers know, by key.
type Origins struct {
	Programs  map[string]Origin
	Variables map[string]Origin
}

// LoadOrigins reads every ledger of the tree (imports/*.yaml). A key two ledgers name belongs to
// the first by the source's name, a key one ledger names twice to its lowest id; the ids the
// import made up for objects the database does not have (not positive) are no origin, and a
// ledger nobody can read has none to give.
func LoadOrigins(t *store.Tree) Origins {
	out := Origins{Programs: map[string]Origin{}, Variables: map[string]Origin{}}
	if t == nil {
		return out
	}
	entries, _ := os.ReadDir(filepath.Join(t.Dir, ImportsDir))
	for _, e := range entries { // sorted by name
		source, ok := strings.CutSuffix(e.Name(), ".yaml")
		if !ok || e.IsDir() || !ValidSource(source) {
			continue
		}
		l, err := LoadLedger(t, source)
		if err != nil || l == nil {
			continue
		}
		serial := KnownSerial(l.Serial)
		for _, part := range []struct {
			from map[int]string
			to   map[string]Origin
		}{{l.Programs, out.Programs}, {l.Variables, out.Variables}} {
			ids := make([]int, 0, len(part.from))
			for id := range part.from {
				if id > 0 {
					ids = append(ids, id)
				}
			}
			sort.Ints(ids)
			for _, id := range ids {
				if _, taken := part.to[part.from[id]]; !taken {
					part.to[part.from[id]] = Origin{ID: id, Serial: serial}
				}
			}
		}
	}
	return out
}
