package assistant

import (
	"os"
	"strings"
	"testing"
)

// Every tool the assistant offers has its words on the page (ui/src/assistant.ts TOOL_WORDS):
// the line under the question never shows a raw tool name.
func TestToolWords(t *testing.T) {
	src, err := os.ReadFile("../../ui/src/assistant.ts")
	if err != nil {
		t.Fatal(err)
	}
	_, table, ok := strings.Cut(string(src), "const TOOL_WORDS")
	if !ok {
		t.Fatal("no TOOL_WORDS in ui/src/assistant.ts")
	}
	table, _, _ = strings.Cut(table, "};")
	for _, set := range []map[string]*tool{tools(), proposalTools(), linkTools(), linkProposalTools(), noteTools()} {
		for name := range set {
			if !strings.Contains(table, "\n    "+name+": ") {
				t.Errorf("the tool %s has no words in TOOL_WORDS", name)
			}
		}
	}
}
