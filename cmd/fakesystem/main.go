// fakesystem serves the fake openccu-lite the page's development and the Playwright tests run
// against (scripts/dev-serve.sh).
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
	"github.com/openccu-lite/lite-addon-logic/internal/fakesys"
)

// FakeKey is the key the scripted model at /llm/ takes; it is no real key of any provider.
const FakeKey = "sk-fake-e2e"

func main() {
	addr := flag.String("addr", "127.0.0.1:18081", "the address to listen on")
	wake := flag.Int("wake-port", 0, "a loopback UDP port that takes Wake-on-LAN packets (0: none)")
	simulator := flag.Bool("simulator", false, "put hm-simulator behind the interfaces (the direct-link specs) instead of the seeded devices")
	devices := flag.String("devices", "", "hm-simulator's device file (default: its lab fixture)")
	deviceArea := flag.Bool("device-area", false, "the fake system of the devices area (internal/devices/fakesys): hm-simulator with the lab devices, their names, rooms and functions, the catalogue's pictures, pairing, firmware and groups")
	flag.Parse()
	if *deviceArea {
		log.Fatal(serveDeviceArea(*addr, *devices))
	}
	s := fakesys.New()
	defer s.Close()
	if *simulator {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		sim, err := fakesys.StartSim(ctx, fakesys.SimOptions{Devices: *devices, Log: os.Stderr})
		if err != nil {
			log.Fatalf("fakesystem: %v", err)
		}
		defer sim.Close()
		if err := s.UseSim(ctx, sim, sim.Devices); err != nil {
			sim.Close()
			log.Fatalf("fakesystem: %v", err)
		}
		if err := s.SeedLinks(ctx); err != nil {
			sim.Close()
			log.Fatalf("fakesystem: %v", err)
		}
		cancel()
		go func() {
			<-sim.Done()
			log.Fatal("fakesystem: hm-simulator ended")
		}()
	} else {
		s.SeedDevices()
	}
	if *wake != 0 {
		if err := s.ListenWake(*wake); err != nil {
			log.Fatalf("fakesystem: %v", err)
		}
	}
	log.Printf("fakesystem: on %s", *addr)
	// the assistant's tests talk to a scripted model under /llm/ (internal/fakellm): its
	// Anthropic endpoint at /llm/anthropic, the OpenAI-compatible one at /llm/openai, the
	// script at /llm/fake/script
	mux := http.NewServeMux()
	mux.Handle("/llm/", http.StripPrefix("/llm", fakellm.New(fakellm.Script{Key: FakeKey})))
	mux.Handle("/", s.Handler())
	log.Fatal(http.ListenAndServe(*addr, mux))
}
