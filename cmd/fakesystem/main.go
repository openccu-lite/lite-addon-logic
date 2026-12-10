// fakesystem serves the fake openccu-lite the page's development and the Playwright tests run
// against (scripts/dev-serve.sh).
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
	"github.com/openccu-lite/lite-addon-logic/internal/fakesys"
)

// FakeKey is the key the scripted model at /llm/ takes; it is no real key of any provider.
const FakeKey = "sk-fake-e2e"

func main() {
	addr := flag.String("addr", "127.0.0.1:18081", "the address to listen on")
	wake := flag.Int("wake-port", 0, "a loopback UDP port that takes Wake-on-LAN packets (0: none)")
	flag.Parse()
	s := fakesys.New()
	defer s.Close()
	if *wake != 0 {
		if err := s.ListenWake(*wake); err != nil {
			log.Fatalf("fakesystem: %v", err)
		}
	}
	s.SeedDevices()
	log.Printf("fakesystem: on %s", *addr)
	// the assistant's tests talk to a scripted model under /llm/ (internal/fakellm): its
	// Anthropic endpoint at /llm/anthropic, the OpenAI-compatible one at /llm/openai, the
	// script at /llm/fake/script
	mux := http.NewServeMux()
	mux.Handle("/llm/", http.StripPrefix("/llm", fakellm.New(fakellm.Script{Key: FakeKey})))
	mux.Handle("/", s.Handler())
	log.Fatal(http.ListenAndServe(*addr, mux))
}
