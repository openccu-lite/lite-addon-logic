package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/engine"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
	"github.com/openccu-lite/lite-addon-logic/internal/system"
)

// Historian answers occulited's recorded history of a datapoint (the system's adapter has it on
// openccu-lite; nil or an error: not available).
type Historian interface {
	History(ctx context.Context, iface, address, datapoint string) ([]HistoryRow, error)
}

// HistoryRow is one recorded value: the time in milliseconds since the epoch and the value.
type HistoryRow struct {
	TS    int64
	Value json.RawMessage
}

// assistantBackend is what the assistant's tools read, on the service, the engine and the
// system. It has no method that changes anything (assistant.Backend).
type assistantBackend struct {
	svc *service.Service
	sys System
}

// Hash answers the version hash of a file: the first 12 hex digits of its SHA-256. A proposal
// names the hash it was made against, so one against a changed file is refused.
func Hash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:6])
}

func clock(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Format("2006-01-02 15:04:05")
}

func (b *assistantBackend) ProgramList() []string {
	eng := b.svc.Engine()
	var out []string
	for _, p := range b.svc.Programs() {
		pr := p.Program
		active := "inactive"
		if pr.Active {
			active = "active"
		}
		var trig []string
		pr.Lines(func(_ int, l *model.Line) {
			if l.Trigger == model.TriggerCheck && l.Time == nil {
				return
			}
			switch {
			case l.Variable != "":
				trig = append(trig, "variable "+l.Variable+" ("+string(l.Trigger)+")")
			case l.Device != nil:
				trig = append(trig, l.Device.String()+" ("+string(l.Trigger)+")")
			case l.Time != nil:
				trig = append(trig, "time "+string(l.Time.Kind))
			}
		})
		if len(trig) == 0 {
			trig = []string{"none (check only)"}
		}
		if len(trig) > 4 {
			trig = append(trig[:4], fmt.Sprintf("+%d more", len(trig)-4))
		}
		last := "never"
		if st, ok := eng.Program(pr.Key); ok && st.LastRun != nil {
			last = clock(st.LastRun.Time)
		}
		line := fmt.Sprintf("%s | %s | %s | triggers: %s | last run: %s", pr.Key, pr.Name, active, strings.Join(trig, "; "), last)
		if n := len(p.Problems); n > 0 {
			line += fmt.Sprintf(" | %d problems", n)
		}
		if pr.HasScript() {
			line += " | holds a kept script"
		}
		out = append(out, line)
	}
	return out
}

func (b *assistantBackend) Program(key string) (string, string, bool) {
	if _, ok := b.svc.Program(key); !ok {
		return "", "", false
	}
	data, err := b.svc.Current(service.KindProgram, key)
	if err != nil {
		return "", "", false
	}
	return string(data), Hash(data), true
}

func valueText(v *model.Variable, value any) string {
	if value == nil {
		return "unknown"
	}
	switch v.Type {
	case model.VarBool, model.VarAlarm:
		bv, _ := value.(bool)
		label := ""
		if v.Labels != nil {
			label = map[bool]string{false: v.Labels.False, true: v.Labels.True}[bv]
		}
		if label != "" {
			return fmt.Sprintf("%v (%s)", bv, label)
		}
	case model.VarList:
		if n, ok := value.(float64); ok && int(n) >= 0 && int(n) < len(v.Entries) {
			return fmt.Sprintf("%q", v.Entries[int(n)])
		}
		if n, ok := value.(int); ok && n >= 0 && n < len(v.Entries) {
			return fmt.Sprintf("%q", v.Entries[n])
		}
	case model.VarNumber:
		if v.Unit != "" {
			return fmt.Sprintf("%v %s", value, v.Unit)
		}
	case model.VarString:
		s := fmt.Sprint(value)
		if len(s) > 200 {
			s = s[:200] + "…"
		}
		return fmt.Sprintf("%q", s)
	}
	return fmt.Sprint(value)
}

func (b *assistantBackend) VariableList(values bool) []string {
	eng := b.svc.Engine()
	var out []string
	for _, v := range b.svc.Variables() {
		line := fmt.Sprintf("%s | %s | %s", v.Key, v.Name, v.Type)
		if values {
			if info, ok := eng.Variable(v.Key); ok {
				line += fmt.Sprintf(" | value %s | changed %s", valueText(v, info.Value), clock(info.Changed))
			}
		}
		out = append(out, line)
	}
	for _, sv := range eng.SystemValues() {
		line := fmt.Sprintf("%s | system value (read only)", sv.Key)
		if values && sv.Known {
			line += fmt.Sprintf(" | value %v", sv.Value)
		}
		out = append(out, line)
	}
	return out
}

func (b *assistantBackend) Variable(key string, values bool) (string, string, bool) {
	data, err := b.svc.Current(service.KindVariable, key)
	if err != nil {
		return "", "", false
	}
	text := string(data)
	if values {
		if info, ok := b.svc.Engine().Variable(key); ok && info.Def != nil {
			text += fmt.Sprintf("# current value: %s (last written %s, last changed %s)\n", valueText(info.Def, info.Value), clock(info.Time), clock(info.Changed))
		}
	}
	return text, Hash(data), true
}

func (b *assistantBackend) VariableLog(key string, limit int) (string, error) {
	entries, err := b.svc.VariableLog(key)
	if err != nil || len(entries) == 0 {
		return "", err
	}
	var lines []string
	for i := len(entries) - 1; i >= 0 && len(lines) < limit; i-- {
		lines = append(lines, clock(entries[i].Time)+" "+fmt.Sprint(entries[i].Value))
	}
	return strings.Join(lines, "\n"), nil
}

func runText(r engine.Run) string {
	return fmt.Sprintf("#%d %s %s: %s", r.Seq, r.Time.Format("2006-01-02"), r.Program, r.Text())
}

func (b *assistantBackend) Run(seq uint64) (string, bool) {
	runs, _ := b.svc.Engine().TracePage("", seq+1, 1)
	if len(runs) == 1 && runs[0].Seq == seq {
		return runText(runs[0]), true
	}
	return "", false
}

func failed(r engine.Run) bool {
	t := r.Text()
	return strings.Contains(t, "failed") || strings.Contains(t, "refused") || strings.Contains(t, "error")
}

func (b *assistantBackend) Runs(program string, limit int, failedOnly bool) []string {
	eng := b.svc.Engine()
	var out []string
	var before uint64
	for range 20 {
		runs, more := eng.TracePage(program, before, 100)
		for _, r := range runs {
			if failedOnly && !failed(r) {
				continue
			}
			out = append(out, runText(r))
			if len(out) >= limit {
				return out
			}
		}
		if !more || len(runs) == 0 {
			break
		}
		before = runs[len(runs)-1].Seq
	}
	return out
}

func (b *assistantBackend) Problems(program string) []string {
	var out []string
	for _, p := range b.svc.Programs() {
		if program != "" && p.Program.Key != program {
			continue
		}
		for _, pr := range p.Problems {
			if program != "" {
				out = append(out, pr)
			} else {
				out = append(out, p.Program.Key+": "+pr)
			}
		}
	}
	return out
}

func (b *assistantBackend) Schedule(program string, values bool) string {
	eng := b.svc.Engine()
	var lines []string
	for _, p := range b.svc.Programs() {
		if program != "" && p.Program.Key != program || !p.Program.HasTime() {
			continue
		}
		for _, tl := range eng.TimeLines(p.Program.Key, 3) {
			var next []string
			for _, e := range tl.Next {
				next = append(next, clock(e.At)+" ("+e.Kind+")")
			}
			state := "armed"
			if !p.Program.Active {
				state = "program inactive"
			}
			if len(next) == 0 {
				next = []string{"none"}
			}
			lines = append(lines, fmt.Sprintf("%s line %d: %s; next: %s", p.Program.Key, tl.Line, state, strings.Join(next, ", ")))
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "(no time modules)")
	}
	if values {
		var pend []string
		for _, pa := range eng.PendingActions() {
			if program != "" && pa.Program != program {
				continue
			}
			pend = append(pend, fmt.Sprintf("#%d due %s: %s, rule %d, activity %d (triggered by %s)", pa.ID, clock(pa.Due), pa.Program, pa.Rule, pa.Index, pa.By))
		}
		if len(pend) > 0 {
			lines = append(lines, "", "delayed activities waiting:")
			lines = append(lines, pend...)
		} else {
			lines = append(lines, "", "(no delayed activities waiting)")
		}
	}
	return strings.Join(lines, "\n")
}

func (b *assistantBackend) Devices(ctx context.Context, query, lang string) ([]string, error) {
	if b.sys == nil {
		return nil, errors.New("the system's devices are not available")
	}
	devs, err := b.sys.Devices(ctx, lang)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(query)
	var out []string
	for _, d := range devs {
		var chs []string
		match := q == "" || strings.Contains(strings.ToLower(d.Name+" "+d.Address+" "+d.Type+" "+d.Interface), q)
		for _, c := range d.Channels {
			s := c.Address + " " + c.Type
			if c.Name != "" {
				s += " \"" + c.Name + "\""
			}
			if len(c.Rooms) > 0 {
				s += " room " + strings.Join(c.Rooms, ", ")
			}
			if len(c.Functions) > 0 {
				s += " function " + strings.Join(c.Functions, ", ")
			}
			if !match && strings.Contains(strings.ToLower(s), q) {
				match = true
			}
			chs = append(chs, s)
		}
		if !match {
			continue
		}
		out = append(out, fmt.Sprintf("%s/%s %s \"%s\"; channels: %s", d.Interface, d.Address, d.Type, d.Name, strings.Join(chs, " | ")))
	}
	return out, nil
}

func (b *assistantBackend) Channel(ctx context.Context, address string, values bool) (string, error) {
	if b.sys == nil {
		return "", errors.New("the system's devices are not available")
	}
	if !strings.Contains(address, "/") || !strings.Contains(address, ":") {
		return "", fmt.Errorf("%q is not Interface/ADDRESS:CHANNEL", address)
	}
	params, err := b.sys.Params(ctx, []string{address})
	if err != nil {
		return "", err
	}
	ps := params[address]
	if len(ps) == 0 {
		return "", fmt.Errorf("no datapoints known for %s (is the address right? find_devices lists them)", address)
	}
	states := map[string]engine.DeviceState{}
	if values {
		states = b.svc.Engine().DeviceStates()
	}
	var lines []string
	for _, p := range ps {
		lines = append(lines, paramLine(address, p, states, values))
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n"), nil
}

func paramLine(address string, p system.Param, states map[string]engine.DeviceState, values bool) string {
	var ops []string
	if p.Read {
		ops = append(ops, "read")
	}
	if p.Write {
		ops = append(ops, "write")
	}
	s := fmt.Sprintf("%s: %s, %s", p.ID, p.Type, strings.Join(ops, "+"))
	if p.Min != nil && p.Max != nil {
		s += fmt.Sprintf(", %v…%v", *p.Min, *p.Max)
	}
	if p.Unit != "" {
		s += " " + p.Unit
	}
	if len(p.Values) > 0 {
		s += ", values: " + strings.Join(p.Values, " | ")
	}
	if values {
		if st, ok := states[address+"/"+p.ID]; ok {
			s += fmt.Sprintf("; last value %v", st.Value)
			if !st.Time.IsZero() {
				s += " at " + clock(st.Time)
			}
			if st.EverySeconds > 0 {
				s += fmt.Sprintf(" (reports about every %ds)", st.EverySeconds)
			}
		}
	}
	return s
}

func (b *assistantBackend) DryRun(program string, line int, value any) (string, error) {
	eng := b.svc.Engine()
	var run engine.Run
	var err error
	if line == 0 {
		run, err = eng.DryRun(program)
	} else {
		run, err = eng.Simulate(program, line, value)
	}
	if err != nil {
		return "", err
	}
	return "dry run (nothing was carried out): " + run.Text(), nil
}

func (b *assistantBackend) Versions(kind, key string, limit int) ([]string, error) {
	entries, err := b.svc.Versions(kind, key, limit)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		out = append(out, fmt.Sprintf("%s %s %s: %s", e.Hash[:min(12, len(e.Hash))], clock(e.Time), e.Author, strings.SplitN(e.Message, "\n", 2)[0]))
	}
	return out, nil
}

func (b *assistantBackend) Version(kind, key, hash string) (string, error) {
	entries, err := b.svc.Versions(kind, key, 200)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Hash, hash) && len(hash) >= 7 {
			data, err := b.svc.Version(kind, key, e.Hash)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("version %s of %s (%s, %s):\n```yaml\n%s```", hash, key, clock(e.Time), e.Author, data), nil
		}
	}
	return "", fmt.Errorf("no version %q of %s", hash, key)
}

func (b *assistantBackend) History(ctx context.Context, datapoint string, limit int) (string, error) {
	h, ok := b.sys.(Historian)
	if !ok || b.sys == nil {
		return "", errors.New("not available on this system: it keeps no datapoint history")
	}
	iface, rest, ok1 := strings.Cut(datapoint, "/")
	i := strings.LastIndex(rest, "/")
	if !ok1 || i < 0 {
		return "", fmt.Errorf("%q is not Interface/ADDRESS:CHANNEL/PARAMETER", datapoint)
	}
	rows, err := h.History(ctx, iface, rest[:i], rest[i+1:])
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "(no values recorded)", nil
	}
	if len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}
	var lines []string
	for _, r := range rows {
		lines = append(lines, clock(time.UnixMilli(r.TS))+" "+string(r.Value))
	}
	return strings.Join(lines, "\n"), nil
}

// installation is the prompt's few lines about this system, counts rounded so they do not
// change the prompt with every program.
func (b *assistantBackend) installation() string {
	round := func(n int) string {
		switch {
		case n < 10:
			return fmt.Sprint(n)
		case n < 100:
			return fmt.Sprintf("about %d", (n+5)/10*10)
		}
		return fmt.Sprintf("about %d", (n+50)/100*100)
	}
	ps, vs := b.svc.Programs(), b.svc.Variables()
	active := 0
	for _, p := range ps {
		if p.Program.Active {
			active++
		}
	}
	st := b.svc.Settings()
	loc := "no location set (astro time modules do not fire)"
	if st.Location != nil {
		loc = "a location is set (astro time modules work)"
	}
	return fmt.Sprintf("Programs: %s (%s active). System variables: %s. Time zone: %s; %s.", round(len(ps)), round(active), round(len(vs)), time.Local.String(), loc)
}
