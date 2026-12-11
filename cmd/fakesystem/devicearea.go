package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/fakesys"
	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
)

// The fake system of the devices area (-device-area), ported with lite-addon-devices (D-129):
// hm-simulator with the lab's devices behind lite-rpc, names for most of them in the metadata,
// and the routes under /dev/ that let a test play the devices - /dev/scenario/<call> is the
// simulator's scenario API.

// names are the names of the lab fixture's devices in the metadata, with their rooms and
// functions - on a device or, as a CCU assigns them, on a channel; the ones left out show how a
// device without a name is listed (and that it is in the Posteingang).
var names = []struct {
	ref, name string
	enums     []string
}{
	{"BidCos-RF.LAB0000001", "Thermostat Bad", []string{"room/og/bad", "function/heizung"}},
	{"BidCos-RF.LAB0000002", "Steckdose Stehlampe", nil},
	{"BidCos-RF.LAB0000002:1", "Steckdose Stehlampe:1", []string{"room/wohnzimmer", "function/licht"}},
	{"BidCos-RF.LAB0000003", "Fensterkontakt Küche", []string{"room/kueche", "function/sicherheit"}},
	{"HmIP-RF.00000000000004", "Rollladen Wohnzimmer", []string{"room/wohnzimmer", "function/verschluss"}},
	{"HmIP-RF.00000000000005", "Access Point Flur", []string{"room/flur"}},
	{"HmIP-RF.00000000000006", "Dimmer Esstisch", []string{"room/wohnzimmer", "function/licht"}},
	{"HmIP-RF.00000000000009", "Wandtaster Diele", []string{"room/flur", "function/licht"}},
	{"HmIP-RF.00000000000012", "Wired Access Point", []string{"room/keller"}},
	{"HmIP-RF.00000000000013", "Eingangsmodul Keller", []string{"room/keller"}},
	{"HmIP-RF.00000000000014", "Schaltaktor Keller", []string{"room/keller", "function/licht"}},
	{"VirtualDevices.INT0000001", "Heizung Obergeschoss", []string{"room/og", "function/heizung"}},
}

// node is a node of the fake system's rooms and functions.
func node(id, de, en string, children ...*fakesys.MetaNode) *fakesys.MetaNode {
	return &fakesys.MetaNode{ID: id, Name: map[string]string{"de": de, "en": en}, Children: children}
}

// enums are the rooms (one nested) and functions of the fake system's metadata.
var enums = map[string]*fakesys.MetaEnum{
	"room": {Name: map[string]string{"de": "Räume", "en": "Rooms"}, Tree: []*fakesys.MetaNode{
		node("wohnzimmer", "Wohnzimmer", "Living room"),
		node("kueche", "Küche", "Kitchen"),
		node("flur", "Flur", "Hall"),
		node("keller", "Keller", "Basement"),
		node("og", "Obergeschoss", "Upper floor", node("bad", "Bad", "Bathroom")),
	}},
	"function": {Name: map[string]string{"de": "Gewerke", "en": "Functions"}, Tree: []*fakesys.MetaNode{
		node("licht", "Licht", "Light"),
		node("heizung", "Heizung", "Heating"),
		node("verschluss", "Verschluss", "Closure"),
		node("sicherheit", "Sicherheit", "Security"),
	}},
}

// serveDeviceArea serves that fake system on addr until the simulator ends.
func serveDeviceArea(addr, devices string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	sim, err := fakesys.StartSim(ctx, fakesys.SimOptions{Devices: devices, Log: os.Stderr})
	cancel()
	if err != nil {
		return err
	}
	defer sim.Close()
	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	sys, err := fakesys.New(ctx, fakesys.Options{Sim: sim, Log: log.Printf})
	cancel()
	if err != nil {
		return err
	}
	defer sys.Close()
	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	if _, err := sim.Scenario(ctx, "addDevice", append([]any{"virtual"}, fakesys.HeatingGroup("INT0000001")...)...); err != nil {
		log.Printf("fakesystem: the heating group: %v", err)
	}
	sys.SeedGroup("Heizung Obergeschoss", "hmip.heating.group", "INT0000001")
	cancel()
	for id, e := range enums {
		sys.Meta.SetEnum(id, e)
	}
	for _, n := range names {
		sys.Meta.SetObject(n.ref, n.name, n.enums...)
	}
	// the assistant's scripted model, as in the other fake system
	mux := http.NewServeMux()
	mux.Handle("/llm/", http.StripPrefix("/llm", fakellm.New(fakellm.Script{Key: FakeKey})))
	mux.Handle("/", sys.Handler())
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.ListenAndServe() }()
	log.Printf("fakesystem (devices area): on %s, the simulator on %v", addr, sim.Ports)
	select {
	case err := <-served:
		return err
	case <-sim.Done():
		_ = srv.Close()
		return fmt.Errorf("fakesystem: the simulator ended")
	}
}
