package assistant

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/openccu-lite/lite-addon-logic/internal/llm"
)

// The prompt: a static part, the same bytes for every conversation (the provider caches it),
// and a dynamic part fixed when a conversation starts (the installation in a few rounded
// lines, the person's own instructions, the memory notes). What the person looks at goes with
// each message, so the conversation's history is only ever appended to.

//go:embed prompts/system.md
var systemPrompt string

// referenceChapters are the handbook's chapters (English) the static prompt carries: the file
// format, when programs run, delays, and the CCU's quirks Logic keeps.
var referenceChapters = []string{"files", "time-fields", "triggers", "else", "delays", "quirks-kept", "quirks-fixed"}

// Static answers the static prompt.
func Static() string {
	var b strings.Builder
	b.WriteString(systemPrompt)
	for _, ch := range referenceChapters {
		text, err := handbook("en", ch)
		if err != nil {
			continue
		}
		b.WriteString("\n")
		b.WriteString(stripAnchors(text))
	}
	return b.String()
}

// stripAnchors removes the handbook's HTML anchors from headings.
func stripAnchors(s string) string {
	for {
		i := strings.Index(s, `<a id="`)
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], "</a>")
		if j < 0 {
			return s
		}
		s = s[:i] + s[i+j+4:]
	}
}

// dynamic answers the conversation's part of the system prompt.
func (a *Assistant) dynamic(lang string) string {
	var b strings.Builder
	b.WriteString("# This installation\n\n")
	if a.o.Installation != nil {
		b.WriteString(a.o.Installation())
		b.WriteString("\n")
	}
	if a.o.Settings.Config().NoRuntimeValues {
		b.WriteString("\nRuntime values are switched off in the settings: you see definitions only - no runs, values, logs or history. Say so when a question needs them.\n")
	}
	if ins := a.o.Settings.Config().Instructions; ins != "" {
		b.WriteString("\n# The person's own instructions\n\n")
		b.WriteString(ins)
		b.WriteString("\n")
	}
	// the notes the assistant kept go along even when it may not write new ones
	if a.o.Notes != nil && (!a.o.Settings.Config().NoNotes || len(a.o.Notes.List()) > 0) {
		b.WriteString("\n# Memory notes\n\n")
		b.WriteString(a.o.Notes.Prompt())
	}
	_ = lang
	return b.String()
}

func (a *Assistant) system(lang string) llm.System {
	return llm.System{Static: Static(), Dynamic: a.dynamic(lang)}
}

// userMessage is the person's message with what they are looking at.
func (a *Assistant) userMessage(c *Conversation, text string, cx Context) string {
	var b strings.Builder
	b.WriteString("<context>\n")
	lang := cx.Lang
	if lang == "" {
		lang = c.lang
	}
	fmt.Fprintf(&b, "page language: %s\n", map[string]string{"de": "German", "en": "English"}[lang])
	if cx.Program != "" {
		if y, h, ok := a.o.Backend.Program(cx.Program); ok {
			fmt.Fprintf(&b, "open program: %s (version %s)\n```yaml\n%s```\n", cx.Program, h, y)
			c.mu.Lock()
			c.read[KindProgram+":"+cx.Program] = true
			c.data = true
			c.mu.Unlock()
		} else {
			fmt.Fprintf(&b, "open program: %s (new, not saved yet)\n", cx.Program)
		}
	}
	if cx.Draft != "" {
		d := cx.Draft
		if len(d) > MaxResult {
			d = d[:MaxResult]
		}
		what := "the editor's unsaved version of it (what the person is editing now)"
		if cx.Program == "" {
			what = "the editor's draft of a new program, not saved yet (what the person is editing now)"
		}
		fmt.Fprintf(&b, "%s:\n```yaml\n%s\n```\n", what, strings.TrimRight(d, "\n"))
	}
	if cx.Run != 0 {
		if r, ok := a.o.Backend.Run(cx.Run); ok {
			fmt.Fprintf(&b, "the run the person asks about (#%d):\n%s\n", cx.Run, r)
		}
	}
	if cx.Problem != "" {
		fmt.Fprintf(&b, "the problem the person asks about: %s\n", cx.Problem)
	}
	if n := c.takeNotices(); len(n) > 0 {
		fmt.Fprintf(&b, "since your last answer: %s\n", strings.Join(n, "; "))
	}
	b.WriteString("</context>\n\n")
	b.WriteString(text)
	return b.String()
}

// Prompt answers the assembled system prompt of a new conversation (the debug route).
func (a *Assistant) Prompt(lang string) string {
	p := a.system(lang)
	return p.Static + "\n\n---\n\n" + p.Dynamic
}
