package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
	"github.com/openccu-lite/lite-addon-logic/internal/system"
)

// The assistant's proposals: checked as a save is checked (the values asked of the system too),
// a program dry-run against the saved ones, and written - for a person's click, or for a
// conversation whose person switched on "apply without asking" - through the service's own
// writes, from the revision the proposal was made against. The history names the assistant;
// the author is the person.

// The history's words for what the assistant's proposals did: kept in English in the commit message, which
// the page words in its language by these very texts (ui/src/versions.ts messageText).
const (
	proposedNew    = "created (proposed by the assistant)"
	proposedChange = "changed (proposed by the assistant)"
	undoneChange   = "put back as it was before the assistant's proposal"
	undoneNew      = "removed again (the assistant's proposal undone)"
)

// secretRef is a secret's placeholder in a file.
var secretRef = regexp.MustCompile(`\{secret:[a-z0-9-]+\}`)

type assistantApplier struct {
	page *pageAPI
	// links composes, checks and applies link proposals (nil: none)
	links Links
}

// NewAssistantApplier makes the assistant's way to check and write proposals.
func NewAssistantApplier(o Options) assistant.Applier {
	return &assistantApplier{page: &pageAPI{svc: o.Service, sys: o.System}, links: o.Links}
}

func problemsError(problems []service.Problem) error {
	out := make([]string, len(problems))
	for i, p := range problems {
		out[i] = p.Message
		if p.Line > 0 {
			out[i] = fmt.Sprintf("line %d: %s", p.Line, p.Message)
		}
	}
	return &service.Error{Code: "invalid", Msg: strings.Join(out, "; ")}
}

// program reads and checks a proposal's text as a program.
func (x *assistantApplier) program(ctx context.Context, key, text string) (*model.Program, error) {
	def, problems, err := x.page.svc.CheckProgramText(key, []byte(text))
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return nil, problemsError(problems)
	}
	if err := x.page.checkValues(ctx, def); err != nil {
		return nil, err
	}
	if err := x.datapoints(ctx, def); err != nil {
		return nil, err
	}
	// a save keeps a program that names what is not there (it is faulty then); a proposal
	// must run, so it is refused with what is missing
	if p := x.page.svc.Engine().DraftProblems(def); len(p) > 0 {
		return nil, &service.Error{Code: "invalid", Msg: "it could not run: " + strings.Join(p, "; ")}
	}
	return def, nil
}

// datapoints holds a proposal's device lines and set activities to what the system says of
// their channels: the datapoint is there, a set one can be written, and a value fits its type,
// range and value list. A channel the system does not describe is left to the save's checks.
// (The page's editor offers only what fits; a model writes text, so it is told here.)
func (x *assistantApplier) datapoints(ctx context.Context, def *model.Program) error {
	if x.page.sys == nil {
		return nil
	}
	type use struct {
		rule  int
		ref   model.Ref
		value any
		write bool
	}
	var uses []use
	seen := map[string]bool{}
	var channels []string
	add := func(u use) {
		uses = append(uses, u)
		if ch := u.ref.Channel(); !seen[ch] {
			seen[ch] = true
			channels = append(channels, ch)
		}
	}
	def.Lines(func(rule int, l *model.Line) {
		if l.Device != nil {
			add(use{rule: rule, ref: *l.Device, value: l.Value})
		}
	})
	def.Actions(func(rule int, a *model.Action) {
		if a.Kind == model.ActionSet && a.Device != nil {
			add(use{rule: rule, ref: *a.Device, value: a.To, write: true})
		}
	})
	if len(channels) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	params, err := x.page.sys.Params(ctx, channels)
	if err != nil {
		return nil
	}
	for _, u := range uses {
		known, ok := params[u.ref.Channel()]
		if !ok {
			continue
		}
		var p *system.Param
		ids := make([]string, len(known))
		for i := range known {
			ids[i] = known[i].ID
			if known[i].ID == u.ref.Param {
				p = &known[i]
			}
		}
		where := fmt.Sprintf("rule %d: %s", u.rule+1, u.ref.Channel())
		switch {
		case p == nil:
			return &service.Error{Code: "invalid", Msg: fmt.Sprintf("%s has no datapoint %s; it has %s", where, u.ref.Param, strings.Join(ids, ", "))}
		case u.write && !p.Write:
			return &service.Error{Code: "invalid", Msg: fmt.Sprintf("%s: %s cannot be written", where, p.ID)}
		case u.value != nil:
			if _, err := p.Fit(u.value); err != nil {
				msg := err.Error()
				if len(p.Values) > 0 {
					msg += "; its values: " + strings.Join(p.Values, ", ")
				}
				return &service.Error{Code: "invalid", Msg: where + ": " + msg}
			}
		}
	}
	return nil
}

func (x *assistantApplier) variable(key, text string) (*model.Variable, error) {
	def, problems, err := x.page.svc.CheckVariableText(key, []byte(text))
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return nil, problemsError(problems)
	}
	return def, nil
}

// outbound answers what a program sends out: its webhooks, commands and Wake-on-LAN targets.
func outbound(p *model.Program) map[assistant.Flag]bool {
	out := map[assistant.Flag]bool{}
	if p == nil {
		return out
	}
	p.Actions(func(_ int, a *model.Action) {
		switch {
		case a.Kind == model.ActionWebhook && a.Webhook != nil:
			out[assistant.Flag{Kind: "webhook", Target: strings.TrimSpace(a.Webhook.Method + " " + a.Webhook.URL)}] = true
		case a.Kind == model.ActionCommand && a.Command != nil:
			target := a.Command.Line
			if !a.Command.Shell || target == "" {
				var args []string
				for _, arg := range a.Command.Args {
					args = append(args, arg.Text)
				}
				target = strings.TrimSpace(target + " " + strings.Join(args, " "))
			}
			out[assistant.Flag{Kind: "command", Target: target}] = true
		case a.Kind == model.ActionWake && a.Wake != nil:
			out[assistant.Flag{Kind: "wake", Target: a.Wake.MAC}] = true
		}
	})
	return out
}

// flags are a proposal's outbound actions the saved program does not have, and its secrets.
func flags(def, base *model.Program, text string) []assistant.Flag {
	var out []assistant.Flag
	had := outbound(base)
	for f := range outbound(def) {
		if !had[f] {
			out = append(out, f)
		}
	}
	seen := map[string]bool{}
	for _, m := range secretRef.FindAllString(text, -1) {
		if !seen[m] {
			seen[m] = true
			out = append(out, assistant.Flag{Kind: "secret", Target: m})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind+out[i].Target < out[j].Kind+out[j].Target })
	return out
}

func (x *assistantApplier) Check(ctx context.Context, kind, key, text string) (*assistant.Checked, error) {
	svc := x.page.svc
	switch kind {
	case assistant.KindProgram:
		def, err := x.program(ctx, key, text)
		if err != nil {
			return nil, err
		}
		c := &assistant.Checked{Key: def.Key, Name: def.Name, Text: string(svc.EncodeProgram(def)), Item: def}
		var base *model.Program
		if key != "" {
			data, rev, err := svc.ProgramSource(key)
			if err != nil {
				return nil, err
			}
			c.Base, c.BaseRev = string(data), rev
			if info, ok := svc.Program(key); ok {
				base = info.Program
			}
		} else {
			active := def.Active
			c.Active = &active
		}
		c.Flags = flags(def, base, c.Text)
		if run, err := svc.Engine().DryRunDraft(def); err == nil {
			c.DryRun = "dry run now (nothing was carried out): " + run.Text()
		} else {
			c.DryRun = "no dry run: " + err.Error()
		}
		return c, nil
	case assistant.KindVariable:
		def, err := x.variable(key, text)
		if err != nil {
			return nil, err
		}
		c := &assistant.Checked{Key: def.Key, Name: def.Name, Text: string(model.EncodeVariable(def))}
		if key != "" {
			data, err := svc.Current(service.KindVariable, key)
			if err != nil {
				return nil, err
			}
			c.Base, c.BaseRev = string(data), service.Revision(data)
		}
		return c, nil
	}
	return nil, fmt.Errorf("no proposals of %q", kind)
}

func (x *assistantApplier) Apply(ctx context.Context, d assistant.DraftView, user string) (string, string, error) {
	svc, author := x.page.svc, repo.Author{Name: user}
	what := proposedChange
	if d.Key == "" {
		what = proposedNew
	}
	switch d.Kind {
	case assistant.KindProgram:
		def, err := x.program(ctx, d.Key, d.Text)
		if err != nil {
			return "", "", err
		}
		p, written, err := svc.ApplyProgram(d.Key, def, d.BaseRev, author, what)
		if err != nil {
			return "", "", err
		}
		return p.Key, service.Revision(written), nil
	case assistant.KindVariable:
		def, err := x.variable(d.Key, d.Text)
		if err != nil {
			return "", "", err
		}
		v, written, err := svc.ApplyVariable(d.Key, def, d.BaseRev, author, what)
		if err != nil {
			return "", "", err
		}
		return v.Key, service.Revision(written), nil
	}
	return "", "", fmt.Errorf("no proposals of %q", d.Kind)
}

func (x *assistantApplier) Undo(ctx context.Context, d assistant.DraftView, user string) error {
	svc, author := x.page.svc, repo.Author{Name: user}
	switch {
	case d.Kind == assistant.KindProgram && d.Key == "":
		return svc.RemoveProgramAt(d.NewKey, d.Written, author, undoneNew)
	case d.Kind == assistant.KindProgram:
		def, problems, err := svc.CheckSource(d.Key, []byte(d.Base))
		if err == nil && len(problems) > 0 {
			err = problemsError(problems)
		}
		if err != nil {
			return err
		}
		_, _, err = svc.ApplyProgram(d.Key, def, d.Written, author, undoneChange)
		return err
	case d.Kind == assistant.KindVariable && d.Key == "":
		return svc.RemoveVariableAt(d.NewKey, d.Written, author, undoneNew)
	case d.Kind == assistant.KindVariable:
		def, err := x.variable(d.Key, d.Base)
		if err != nil {
			return err
		}
		_, _, err = svc.ApplyVariable(d.Key, def, d.Written, author, undoneChange)
		return err
	}
	return fmt.Errorf("no proposals of %q", d.Kind)
}

func (x *assistantAPI) draftRoutes(api *http.ServeMux) {
	handle(api, "GET /api/v1/assistant/conversations/{id}/proposals", x.proposals)
	handle(api, "POST /api/v1/assistant/conversations/{id}/proposals/{pid}/apply", x.proposal)
	handle(api, "POST /api/v1/assistant/conversations/{id}/proposals/{pid}/discard", x.proposal)
	handle(api, "POST /api/v1/assistant/conversations/{id}/proposals/{pid}/undo", x.proposal)
}

func (x *assistantAPI) proposals(w http.ResponseWriter, r *http.Request) {
	c, ok := x.conv(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"proposals": c.Proposals()})
}

// proposal applies, discards or undoes a proposal: a person's click.
func (x *assistantAPI) proposal(w http.ResponseWriter, r *http.Request) {
	c, ok := x.conv(w, r)
	if !ok {
		return
	}
	id, user := r.PathValue("pid"), author(r).Name
	var d assistant.DraftView
	var err error
	switch r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:] {
	case "apply":
		d, err = x.a.Apply(r.Context(), c, id, user)
	case "discard":
		d, err = x.a.Discard(c, id)
	default:
		d, err = x.a.Undo(r.Context(), c, id, user)
	}
	var ae *assistant.Error
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{"proposal": d})
	case errors.As(err, &ae):
		assistantFail(w, err)
	default:
		fail(w, err)
	}
}
