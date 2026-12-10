package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/openccu-lite/lite-addon-logic/docs"
	"github.com/openccu-lite/lite-addon-logic/internal/llm"
)

// Backend is what the tools read. It has no method that changes anything: the restriction is
// the type, not a check - an instruction hidden in a device name has nothing to call. The
// service's adapter (httpapi) implements it; each answer is text for the model.
type Backend interface {
	// ProgramList is one line per program: key, name, active, triggers, last run, problems.
	ProgramList() []string
	// Program answers a program's file (with the device names as comments) and its version
	// hash; ok false when there is none.
	Program(key string) (yaml, hash string, ok bool)
	// VariableList is one line per variable: key, name, type, value, last change.
	VariableList(values bool) []string
	// Variable answers a variable's file, its version hash, and with values its value.
	Variable(key string, values bool) (yaml, hash string, ok bool)
	// VariableLog is the logged values of a variable ("" when it keeps none).
	VariableLog(key string, limit int) (string, error)
	// Run answers one entry of the trace by its number.
	Run(seq uint64) (string, bool)
	// Runs are the trace's entries, newest first, as text.
	Runs(program string, limit int, failedOnly bool) []string
	// Problems lists the programs' problems ("key: problem"), of one program or all.
	Problems(program string) []string
	// Schedule is the armed time modules with their next times, and with values the pending
	// delayed activities.
	Schedule(program string, values bool) string
	// Devices lists the system's devices matching a query (name, room, address, type) in a
	// language.
	Devices(ctx context.Context, query, lang string) ([]string, error)
	// Channel describes a channel's datapoints; with values their last values.
	Channel(ctx context.Context, address string, values bool) (string, error)
	// DryRun evaluates a program now without carrying anything out (line > 0: as if that line
	// had just reported value).
	DryRun(program string, line int, value any) (string, error)
	// Versions lists a program's or variable's history; Version answers one version's file.
	Versions(kind, key string, limit int) ([]string, error)
	Version(kind, key, hash string) (string, error)
	// History is occulited's recorded history of a datapoint (an error when the system keeps
	// none of it).
	History(ctx context.Context, datapoint string, limit int) (string, error)
}

// MaxResult bounds a tool's answer; a longer one is cut with a note to narrow or page.
const MaxResult = 24 << 10

// PageSize is the lines of a list a page holds.
const PageSize = 60

// tool is one tool: its definition and what it does.
type tool struct {
	def llm.Tool
	// runtime: the tool reads runtime values (refused when the settings forbid them)
	runtime bool
	// describe is the one line the page shows for a call
	describe func(in map[string]any) string
	run      func(ctx context.Context, t *turn, in map[string]any) (string, error)
}

func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func strs(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

func sArg(in map[string]any, k string) string {
	s, _ := in[k].(string)
	return strings.TrimSpace(s)
}

func iArg(in map[string]any, k string, def int) int {
	switch v := in[k].(type) {
	case float64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	}
	return def
}

func listArg(in map[string]any, k string) []string {
	var out []string
	switch v := in[k].(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case string:
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// errTool is a tool's refusal the model reads (and can act on).
type errTool string

func (e errTool) Error() string { return string(e) }

// page answers one page of lines, matching a query, with a line saying what is left.
func page(lines []string, query string, pageNo int) string {
	if query != "" {
		q := strings.ToLower(query)
		var m []string
		for _, l := range lines {
			if strings.Contains(strings.ToLower(l), q) {
				m = append(m, l)
			}
		}
		lines = m
	}
	if len(lines) == 0 {
		return "(none)"
	}
	if pageNo < 1 {
		pageNo = 1
	}
	from := (pageNo - 1) * PageSize
	if from >= len(lines) {
		return fmt.Sprintf("(no page %d: %d entries, %d pages)", pageNo, len(lines), (len(lines)+PageSize-1)/PageSize)
	}
	to := min(from+PageSize, len(lines))
	out := strings.Join(lines[from:to], "\n")
	if to < len(lines) || from > 0 {
		out += fmt.Sprintf("\n(entries %d-%d of %d; page %d of %d)", from+1, to, len(lines), pageNo, (len(lines)+PageSize-1)/PageSize)
	}
	return out
}

// capText cuts a result at MaxResult.
func capText(s string) string {
	if len(s) <= MaxResult {
		return s
	}
	cut := MaxResult
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + fmt.Sprintf("\n… (cut at %d of %d bytes: narrow the question or ask for fewer items or a page)", cut, len(s))
}

// tools answers every tool of the assistant, by name.
func tools() map[string]*tool {
	ts := []*tool{
		{
			def: llm.Tool{Name: "list_programs", Description: "List the programs: one line each with key, name, active or not, what triggers it, the last run and the number of problems. Filter with query (matches any part of the line); 60 lines a page.",
				Schema: obj(map[string]any{"query": str("text the line must contain (a name, key, address, variable)"), "page": integer("page number, from 1")})},
			describe: func(in map[string]any) string { return "programs " + sArg(in, "query") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return page(t.a.o.Backend.ProgramList(), sArg(in, "query"), iArg(in, "page", 1)), nil
			},
		},
		{
			def: llm.Tool{Name: "get_programs", Description: "Read programs as their YAML files (device references carry the device's name as a comment) with each one's version hash and problems. Up to 8 keys in one call.",
				Schema: obj(map[string]any{"keys": strs("program keys, at most 8")}, "keys")},
			describe: func(in map[string]any) string { return strings.Join(listArg(in, "keys"), ", ") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				keys := listArg(in, "keys")
				if len(keys) == 0 {
					return "", errTool("name at least one key")
				}
				if len(keys) > 8 {
					return "", errTool("at most 8 keys in one call")
				}
				var b strings.Builder
				for _, k := range keys {
					y, h, ok := t.a.o.Backend.Program(k)
					if !ok {
						fmt.Fprintf(&b, "## %s\n(no program with this key - list_programs shows the keys)\n\n", k)
						continue
					}
					t.read(KindProgram + ":" + k)
					fmt.Fprintf(&b, "## %s (version %s)\n```yaml\n%s```\n", k, h, y)
					if ps := t.a.o.Backend.Problems(k); len(ps) > 0 {
						fmt.Fprintf(&b, "problems:\n- %s\n", strings.Join(ps, "\n- "))
					}
					b.WriteString("\n")
				}
				return b.String(), nil
			},
		},
		{
			def: llm.Tool{Name: "list_variables", Description: "List the system variables: one line each with key, name, type, and (when allowed) the current value and last change. Filter with query; 60 lines a page.",
				Schema: obj(map[string]any{"query": str("text the line must contain"), "page": integer("page number, from 1")})},
			describe: func(in map[string]any) string { return "variables " + sArg(in, "query") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return page(t.a.o.Backend.VariableList(t.values), sArg(in, "query"), iArg(in, "page", 1)), nil
			},
		},
		{
			def: llm.Tool{Name: "get_variables", Description: "Read system variables as their YAML files with the version hash and (when allowed) the current value; with log=true also the logged values of a logged variable. Up to 8 keys.",
				Schema: obj(map[string]any{"keys": strs("variable keys, at most 8"), "log": map[string]any{"type": "boolean", "description": "include the logged values"}}, "keys")},
			describe: func(in map[string]any) string { return strings.Join(listArg(in, "keys"), ", ") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				keys := listArg(in, "keys")
				if len(keys) == 0 || len(keys) > 8 {
					return "", errTool("name 1 to 8 keys")
				}
				withLog, _ := in["log"].(bool)
				var b strings.Builder
				for _, k := range keys {
					y, h, ok := t.a.o.Backend.Variable(k, t.values)
					if !ok {
						fmt.Fprintf(&b, "## %s\n(no variable with this key)\n\n", k)
						continue
					}
					t.read(KindVariable + ":" + k)
					fmt.Fprintf(&b, "## %s (version %s)\n```yaml\n%s```\n", k, h, y)
					if withLog {
						if !t.values {
							b.WriteString("(the log is a runtime value; the settings do not allow runtime values)\n")
						} else if l, err := t.a.o.Backend.VariableLog(k, 100); err == nil && l != "" {
							b.WriteString("log (newest first):\n" + l + "\n")
						}
					}
					b.WriteString("\n")
				}
				return b.String(), nil
			},
		},
		{
			def: llm.Tool{Name: "search", Description: "Find where a text occurs: in program and variable files (names, keys, addresses, datapoints, notes). Answers the keys with the matching lines.",
				Schema: obj(map[string]any{"text": str("the text to find, at least 2 characters")}, "text")},
			describe: func(in map[string]any) string { return sArg(in, "text") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.search(sArg(in, "text"))
			},
		},
		{
			def: llm.Tool{Name: "get_problems", Description: "The problems Logic found in the programs (broken references, values that do not fit): a program with problems does not run. Of one program, or all.",
				Schema: obj(map[string]any{"program": str("a program key; empty for all")})},
			describe: func(in map[string]any) string { return sArg(in, "program") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return page(t.a.o.Backend.Problems(sArg(in, "program")), "", 1), nil
			},
		},
		{
			def: llm.Tool{Name: "get_runs", Description: "The run trace, newest first: when a program ran, what triggered it (with the value and the one before), each condition line's truth, the activities and their results, and why a program was not triggered. Of one program or all; limit up to 50.",
				Schema: obj(map[string]any{"program": str("a program key; empty for all programs"), "limit": integer("how many entries, 1-50 (default 20)"), "failed_only": map[string]any{"type": "boolean", "description": "only runs with a failed activity or a refusal"}})},
			runtime:  true,
			describe: func(in map[string]any) string { return sArg(in, "program") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				limit := iArg(in, "limit", 20)
				if limit < 1 || limit > 50 {
					limit = 20
				}
				failed, _ := in["failed_only"].(bool)
				runs := t.a.o.Backend.Runs(sArg(in, "program"), limit, failed)
				if len(runs) == 0 {
					return "(no runs recorded)", nil
				}
				return strings.Join(runs, "\n\n"), nil
			},
		},
		{
			def: llm.Tool{Name: "get_schedule", Description: "The time modules that are armed, with their next times, and (when allowed) the delayed activities waiting to be carried out. Of one program or all.",
				Schema: obj(map[string]any{"program": str("a program key; empty for all")})},
			describe: func(in map[string]any) string { return sArg(in, "program") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.a.o.Backend.Schedule(sArg(in, "program"), t.values), nil
			},
		},
		{
			def: llm.Tool{Name: "find_devices", Description: "Find the system's devices by name, room, function, address or type: each with its interface, address, type and channels (address, type, name, rooms). Look a device up here before using it in a program - never guess an address.",
				Schema: obj(map[string]any{"query": str("text to match; empty lists all (paged)"), "page": integer("page number, from 1")})},
			describe: func(in map[string]any) string { return sArg(in, "query") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				lines, err := t.a.o.Backend.Devices(ctx, sArg(in, "query"), t.lang)
				if err != nil {
					return "", err
				}
				return page(lines, "", iArg(in, "page", 1)), nil
			},
		},
		{
			def: llm.Tool{Name: "get_channel", Description: "A channel's datapoints: type, read/write/event, unit, range, enum values - and (when allowed) the last value Logic saw and when. The address as Interface/ADDRESS:CHANNEL, e.g. HmIP-RF/0001D3C99C5F2A:1.",
				Schema: obj(map[string]any{"address": str("Interface/ADDRESS:CHANNEL")}, "address")},
			describe: func(in map[string]any) string { return sArg(in, "address") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.a.o.Backend.Channel(ctx, sArg(in, "address"), t.values)
			},
		},
		{
			def: llm.Tool{Name: "dry_run", Description: "Evaluate a saved program now against the current values without carrying anything out: which rule would run and why. With line and value: as if that condition line (counted from 1 over the program's condition lines) had just reported the value.",
				Schema: obj(map[string]any{"program": str("the program key"), "line": integer("a condition line, from 1 (optional)"), "value": map[string]any{"description": "the value for that line (optional)"}}, "program")},
			runtime:  true,
			describe: func(in map[string]any) string { return sArg(in, "program") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.a.o.Backend.DryRun(sArg(in, "program"), iArg(in, "line", 0), in["value"])
			},
		},
		{
			def: llm.Tool{Name: "get_versions", Description: "The history of a program or variable: one line per version (hash, time, author, what changed); with hash, that version's file.",
				Schema: obj(map[string]any{"kind": map[string]any{"type": "string", "enum": []string{"program", "variable"}}, "key": str("the key"), "hash": str("a version hash from the list (optional)"), "limit": integer("versions to list, up to 30")}, "kind", "key")},
			describe: func(in map[string]any) string { return sArg(in, "key") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				kind, key := sArg(in, "kind"), sArg(in, "key")
				if kind != "program" && kind != "variable" {
					return "", errTool("kind is program or variable")
				}
				if h := sArg(in, "hash"); h != "" {
					return t.a.o.Backend.Version(kind, key, h)
				}
				limit := iArg(in, "limit", 10)
				if limit < 1 || limit > 30 {
					limit = 10
				}
				lines, err := t.a.o.Backend.Versions(kind, key, limit)
				if err != nil {
					return "", err
				}
				return page(lines, "", 1), nil
			},
		},
		{
			def: llm.Tool{Name: "read_handbook", Description: "Read a chapter of Logic's handbook in the user's language: the file format, the forms of conditions and activities, time modules, the quirks of the CCU and what Logic does about them. Without topic: the list of chapters.",
				Schema: obj(map[string]any{"topic": str("a chapter's anchor from the list (empty for the list)")})},
			describe: func(in map[string]any) string { return sArg(in, "topic") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return handbook(t.lang, sArg(in, "topic"))
			},
		},
		{
			def: llm.Tool{Name: "get_device_history", Description: "The values the system recorded for a datapoint over time (the system's own datapoint history: only datapoints on its list), newest last. The datapoint as Interface/ADDRESS:CHANNEL/PARAMETER.",
				Schema: obj(map[string]any{"datapoint": str("Interface/ADDRESS:CHANNEL/PARAMETER"), "limit": integer("rows, up to 200 (default 50)")}, "datapoint")},
			runtime:  true,
			describe: func(in map[string]any) string { return sArg(in, "datapoint") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				limit := iArg(in, "limit", 50)
				if limit < 1 || limit > 200 {
					limit = 50
				}
				return t.a.o.Backend.History(ctx, sArg(in, "datapoint"), limit)
			},
		},
	}
	out := map[string]*tool{}
	for _, t := range ts {
		out[t.def.Name] = t
	}
	return out
}

// handbook answers a chapter of the guide, or the list of chapters.
func handbook(lang, topic string) (string, error) {
	if _, ok := docs.Languages[lang]; !ok {
		lang = "en"
	}
	chs, err := docs.Chapters(lang)
	if err != nil {
		return "", err
	}
	if topic == "" {
		var b strings.Builder
		for _, c := range chs {
			fmt.Fprintf(&b, "%s: %s\n", c.Anchor, c.Title)
		}
		return b.String(), nil
	}
	src, _ := docs.Source(lang)
	text := string(src)
	start := strings.Index(text, `<a id="`+topic+`"></a>`)
	if start < 0 {
		return "", errTool(fmt.Sprintf("no chapter %q; read_handbook without topic lists them", topic))
	}
	start = strings.LastIndex(text[:start], "\n") + 1
	level := 0
	for level < len(text)-start && text[start+level] == '#' {
		level++
	}
	end := len(text)
	marker := "\n" + strings.Repeat("#", level) + " "
	if i := strings.Index(text[start+1:], marker); i >= 0 {
		end = start + 1 + i
	}
	// also a shallower heading ends it
	for l := level - 1; l >= 1; l-- {
		if i := strings.Index(text[start+1:], "\n"+strings.Repeat("#", l)+" "); i >= 0 && start+1+i < end {
			end = start + 1 + i
		}
	}
	return text[start:end], nil
}

// describe is the line the page shows for a call.
func describe(tl *tool, input json.RawMessage) string {
	var in map[string]any
	_ = json.Unmarshal(input, &in)
	d := tl.describe(in)
	if r := []rune(strings.TrimSpace(d)); len(r) > 80 {
		d = string(r[:79]) + "…"
	}
	return strings.TrimSpace(d)
}

// toolDefs answers the tools' definitions, sorted.
func toolDefs(all map[string]*tool) []llm.Tool {
	var out []llm.Tool
	for _, t := range all {
		out = append(out, t.def)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// call runs one tool call.
func (t *turn) call(ctx context.Context, c llm.ToolCall) (string, bool) {
	tl := t.c.tools[c.Name]
	if tl == nil {
		return fmt.Sprintf("there is no tool %q", c.Name), true
	}
	var in map[string]any
	if err := json.Unmarshal(c.Input, &in); err != nil || in == nil {
		return "the input is not a JSON object: " + string(c.Input), true
	}
	if tl.runtime && !t.values {
		return "not allowed by the settings: runtime values (runs, values, logs, history) are switched off - say so and work with the definitions", true
	}
	out, err := tl.run(ctx, t, in)
	if err != nil {
		var et errTool
		if errors.As(err, &et) {
			return string(et), true
		}
		return "failed: " + err.Error(), true
	}
	return capText(out), false
}

// search finds a text in the programs' and variables' files.
func (t *turn) search(text string) (string, error) {
	if len([]rune(text)) < 2 {
		return "", errTool("search for at least 2 characters")
	}
	q := strings.ToLower(text)
	var out []string
	look := func(kind, key, file string) {
		var hits []string
		for _, l := range strings.Split(file, "\n") {
			if strings.Contains(strings.ToLower(l), q) {
				hits = append(hits, "  "+strings.TrimSpace(l))
				if len(hits) == 5 {
					hits = append(hits, "  …")
					break
				}
			}
		}
		if len(hits) > 0 {
			out = append(out, kind+" "+key+":\n"+strings.Join(hits, "\n"))
		}
	}
	b := t.a.o.Backend
	for _, line := range b.ProgramList() {
		key, _, _ := strings.Cut(line, " ")
		if y, _, ok := b.Program(key); ok {
			look("program", key, y)
		}
	}
	for _, line := range b.VariableList(false) {
		key, _, _ := strings.Cut(line, " ")
		if y, _, ok := b.Variable(key, false); ok {
			look("variable", key, y)
		}
	}
	if len(out) == 0 {
		return "(not found in any program or variable)", nil
	}
	t.c.mu.Lock()
	t.c.data = true
	t.c.mu.Unlock()
	return strings.Join(out, "\n"), nil
}
