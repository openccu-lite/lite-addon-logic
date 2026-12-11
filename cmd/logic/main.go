// logic is the lite-addon-logic daemon: CCU-style programs and system variables for openccu-lite.
// It serves its page and API on the loopback behind lighttpd's proxy of /addons/logic/ and, on a
// second loopback port, the interface process "Logic" that lite-rpc offers like the radios'
// interfaces. openccu-lite only; no listening port beyond the loopback.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
	bservice "github.com/openccu-lite/lite-addon-logic/internal/bridge/service"
	bstore "github.com/openccu-lite/lite-addon-logic/internal/bridge/store"
	bsystem "github.com/openccu-lite/lite-addon-logic/internal/bridge/system"
	devapi "github.com/openccu-lite/lite-addon-logic/internal/devices/api"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/devdb"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/firmware"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/functest"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/inbox"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/metawrite"
	dmodel "github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/removal"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/settings"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/taxonomy"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/teachin"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/undo"
	"github.com/openccu-lite/lite-addon-logic/internal/engine"
	"github.com/openccu-lite/lite-addon-logic/internal/hdc"
	"github.com/openccu-lite/lite-addon-logic/internal/httpapi"
	"github.com/openccu-lite/lite-addon-logic/internal/importer"
	"github.com/openccu-lite/lite-addon-logic/internal/links"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/outbound"
	"github.com/openccu-lite/lite-addon-logic/internal/pace"
	"github.com/openccu-lite/lite-addon-logic/internal/prefs"
	"github.com/openccu-lite/lite-addon-logic/internal/regadom"
	"github.com/openccu-lite/lite-addon-logic/internal/rpciface"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
	"github.com/openccu-lite/lite-addon-logic/internal/system"
	"github.com/openccu-lite/lite-addon-logic/internal/watchdog"
)

// version is set by the build (-ldflags "-X main.version=…").
var version = "dev"

type options struct {
	addonDir, confDir, id string
	port, rpcPort         int
	base, basePath, www   string
	web                   string
	tokenFile             string
	noSession             bool
	devClock              string
	devWakePort           int
	statusEvery           time.Duration
}

func main() {
	log.SetFlags(0) // the journal adds the time
	if len(os.Args) > 1 && os.Args[1] == "anonymise" {
		os.Exit(anonymise(os.Args[2:], os.Stdout, os.Stderr))
	}
	var o options
	flag.StringVar(&o.addonDir, "addon-dir", "/usr/local/addons/logic", "the addon's directory (app/, var/)")
	flag.StringVar(&o.confDir, "conf-dir", "/usr/local/etc/config/addons/logic", "the data directory (tree/: programs and variables as files; state/: values; mode 0700)")
	flag.StringVar(&o.id, "id", "logic", "the addon id (token file, base path)")
	flag.IntVar(&o.port, "port", 8301, "the loopback port lighttpd proxies to")
	flag.IntVar(&o.rpcPort, "rpc-port", 31310, "the loopback port of the interface process \"Logic\" (the manifest's runtime.rpc_interface)")
	// occulited itself, not lighttpd in front of it: the address openccu-lite documents for an
	// addon's backend (occulited's docs/system-api.md, "The address for addons"). While occulited
	// (re)starts it refuses the connection where lighttpd answered 503: both are a failure here, the
	// polls and the retries ask again at their pace as before. Older systems answer the same at both.
	flag.StringVar(&o.base, "system", "http://127.0.0.1:8183", "openccu-lite's URL (occulited's own address; http://127.0.0.1 goes through lighttpd)")
	// the WebUI's files - the device pictures, the device database and its texts - are the web
	// server's, not occulited's
	flag.StringVar(&o.web, "web", "http://127.0.0.1", "the system's web server (the WebUI's device pictures and device database)")
	flag.StringVar(&o.basePath, "base-path", "", "the path the page is served at (/addons/<id> by default)")
	flag.StringVar(&o.www, "www", "", "the built page (<addon-dir>/app by default)")
	flag.StringVar(&o.tokenFile, "token-file", "", "a token file for the system's API (the addon's own token by default)")
	flag.BoolVar(&o.noSession, "no-session-check", false, "serve the page without the session check (development only)")
	flag.StringVar(&o.devClock, "dev-clock", "", "development only: run on a clock that stands still at this time (RFC 3339) and is moved through /api/v1/dev/clock")
	flag.IntVar(&o.devWakePort, "dev-wake-port", 0, "development only: the UDP port Wake-on-LAN packets go to (9 by default)")
	flag.DurationVar(&o.statusEvery, "status-every", time.Minute, "how often the number of service messages and the duty cycle are asked from the interface processes")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if o.basePath == "" {
		o.basePath = "/addons/" + o.id
	}
	if o.www == "" {
		o.www = filepath.Join(o.addonDir, "app")
	}
	if err := run(o); err != nil {
		log.Fatalf("logic: %v", err)
	}
}

func bootID() string {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// The daemon's memory on a small system: the Go runtime collects when the heap has doubled
// since the last collection, so a process holds up to twice what it uses. Here a collection
// comes when the heap has grown by half - measured on a Raspberry Pi 4 with 300 programs and
// 800 variables under load: 17 MB held where it was 22, for a seventh more processor time.
// (A memory limit close to what is in use was tried and is not set: the collector then runs
// without end - four to six times the processor time. Handing free memory back every minute
// changed nothing.) GOGC in the environment takes precedence, as for every Go program.
const memoryGC = 50

func tuneMemory() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(memoryGC)
	}
}

func run(o options) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	tuneMemory()
	logf := func(format string, args ...any) { log.Printf("logic: "+format, args...) }

	// the system: device writes go out through lite-rpc, the datapoints' values come in from its
	// state store and event stream, the devices' names from its metadata
	var token addonkit.TokenSource = addonkit.AddonToken(o.id)
	if o.tokenFile != "" {
		token = &addonkit.FileToken{Path: o.tokenFile}
	}
	lite := litesource.New(o.base, token)
	lite.Log = logf
	// the addon's one pacer: every write to a device - the programs', a direct link's plan, the
	// devices area's settings and function test - keeps the pause between radio writes (the
	// setting), and one configuration change at a time per interface
	pacer := &pace.Pacer{}
	writer := &system.Writer{Lite: lite, Pace: pacer}
	names := &system.Names{Lite: lite}
	// the clock: the system's - whose time modules wait until it is set - or, for the page's
	// tests, one that stands still until it is moved
	// webhooks and Wake-on-LAN go out through a few workers of their own; the secrets a
	// webhook names are the service's
	var svc *service.Service
	// a command runs in the addon's var/ directory
	varDir := filepath.Join(o.addonDir, "var")
	_ = os.MkdirAll(varDir, 0o755)
	sender := &outbound.Sender{UserAgent: "lite-addon-logic/" + version, WakePort: o.devWakePort, Secret: func(name string) (string, bool) { return svc.Secret(name) }, Dir: varDir}
	so := service.Options{Dir: o.confDir, Writer: writer, Caller: sender, Pacer: writer.SetGap, Names: names.Name, Log: logf, ClockReady: clockSynchronised}
	var devClock *engine.FakeClock
	if o.devClock != "" {
		at, err := time.Parse(time.RFC3339, o.devClock)
		if err != nil {
			return fmt.Errorf("-dev-clock: %v", err)
		}
		devClock = engine.NewFakeClock(at.In(time.Local))
		so.Clock, so.ClockReady = devClock, nil
		logf("DEVELOPMENT CLOCK: the time stands at %s until it is moved", at.Format(time.RFC3339))
	}
	var err error
	if svc, err = service.Open(so); err != nil {
		return err
	}
	feed := &system.Feed{Lite: lite, Sink: svc.Engine(), Own: rpciface.Interface, Log: logf}
	svc.OnChange(feed.Kick)
	go feed.Run(ctx)
	// the counters the device helpers follow: their maxima come from the devices' descriptions
	maxima := &system.Maxima{Params: &system.Catalog{Lite: lite, Own: rpciface.Interface}, Sink: svc.Engine(), Log: logf}
	svc.OnChange(maxima.Kick)
	go maxima.Run(ctx)
	// the HmIP keys the programs' conditions name are told to the system as used - their presses
	// are reported only then (on a CCU ReGa does it)
	usage := &system.Usage{Lite: lite, Sink: svc.Engine(), Log: logf}
	svc.OnChange(usage.Kick)
	// the number of service messages and the duty cycle (the system values service-messages and
	// duty-cycle), asked from the interface processes every minute
	status := &system.Status{Lite: lite, Sink: svc.Engine(), Own: rpciface.Interface, Every: o.statusEvery, Log: logf}
	go status.Run(ctx)
	// the direct links: read from the interface processes, kept in memory, read again when the
	// event stream says they changed
	// the journal of the changes made to them through Logic
	journal := &links.Journal{Path: filepath.Join(o.confDir, "state", "links-journal.jsonl")}
	linkReader := &links.Reader{Lite: lite, Own: rpciface.Interface, Data: &hdc.Data{FS: httpapi.DeviceDataFS(o.www)}, Log: logf, Pace: pacer,
		Writers: func() map[string][]links.ProgramRef { return programWriters(svc) }, Journal: journal}
	go linkReader.Run(ctx)
	// the bridges across interfaces (ccu-addon-longpressdim's function): bridges/<id>.yaml in the
	// tree, the relay on an event stream and a writer of its own; their HmIP senders are told as
	// used together with the programs' keys
	bridgeStore, err := bstore.Open(svc.Tree().Dir, svc.Record)
	if err != nil {
		return err
	}
	for path, why := range bridgeStore.Bad {
		logf("the file %s is not used: %s", path, why)
	}
	bridges := bservice.New(bservice.Options{System: bsystem.NewLite(lite), Store: bridgeStore, Settings: bstore.OpenSettings(filepath.Join(o.confDir, "state")), Log: logf, UsageKick: usage.Kick})
	usage.Sink = usageSink{svc.Engine(), bridges}
	go usage.Run(ctx)
	go bridges.Run(ctx)
	boot := bootID()
	first := svc.SystemStart(boot)
	if first {
		logf("the first start after a boot of the system")
	}
	// once per boot of the system the programs are evaluated as the CCU does at its start -
	// when the clock is set and every device datapoint these programs look at has a value (right
	// after a boot the radio interfaces are still starting), or after five minutes
	go svc.StartEvaluation(ctx, boot, first, func() bool { return svc.Engine().ClockSet() && len(svc.Engine().StartUnknown()) == 0 }, 5*time.Minute, time.Second)
	// where the sun stands (the system values sun-azimuth and sun-elevation), every five minutes
	go func() {
		tick := time.NewTicker(5 * time.Minute)
		defer tick.Stop()
		for {
			svc.Engine().UpdateSun()
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	// the system's watchdog (the manifest's runtime.watchdog_seconds): "alive" only while the
	// engine answers - its lock can be had and its time modules' timer has not overslept - so a
	// daemon that hangs is restarted. Without the service manager's socket nothing is sent.
	wd, every, err := watchdog.Open(os.Getenv)
	if err != nil {
		logf("watchdog: %v", err)
	}
	defer wd.Close()
	go watchdog.Run(ctx, wd, every, func() error { return svc.Engine().Healthy(watchdog.Seconds * time.Second / 2) }, logf)
	// what goes to storage and when is the saver's (service/saver.go): the delayed activities
	// and what must not be lost within seconds, what changed otherwise seldom, the rest at the
	// settings' interval and at the stop
	saved := make(chan struct{})
	go func() {
		defer close(saved)
		svc.RunSaver(ctx, service.Pace{})
	}()

	// the interface process "Logic": variables and programs as devices, on its own loopback port
	iface := rpciface.New(rpciface.Options{Backend: rpciface.ServiceBackend{Svc: svc}, Version: version, Log: logf,
		SubscribersFile: filepath.Join(varDir, "subscribers.json"),
		Names:           rpciface.MetaNames{Client: systemClient(o), Base: o.base}})
	svc.Subscribe(iface.Notify)
	svc.OnChange(iface.Changed)
	il, err := addonkit.Listen(o.rpcPort, "")
	if err != nil {
		return err
	}
	isrv := &http.Server{Handler: iface.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go iface.Run(ctx)
	go func() {
		if err := isrv.Serve(il); err != nil && err != http.ErrServerClosed {
			logf("the interface stopped: %v", err)
		}
	}()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = isrv.Shutdown(sctx)
	}()
	logf("the interface %s answers on %s", rpciface.Interface, il.Addr())

	// without the session check (development and the page's tests) a request may name the tier it
	// stands for in X-Logic-Dev-Tier (administer, configure, operate, read): the routes then
	// answer as for such a session. Never without -no-session-check.
	wrap := devTier
	// the account's settings of the addon (the expert view): with the system, in memory without
	// the session check
	var userPrefs httpapi.Prefs = &prefs.Client{Base: o.base, Addon: o.id}
	if o.noSession {
		userPrefs = &prefs.Memory{}
	}
	if !o.noSession {
		c := addonkit.NewChecker(addonkit.SessionOptions{Base: o.base, Need: addonkit.LevelUser, AddonID: o.id, OnRefused: func(r *http.Request, reason string) {
			logf("refused %s %s: %s", r.Method, r.URL.Path, reason)
		}})
		wrap = c.Handler
	}
	// the devices area (D-129): the device model, read from every interface and the metadata
	devices, stopDevices := startDevices(o, lite, token, pacer, httpapi.DeviceRefs{Svc: svc}, logf)
	defer stopDevices()
	ho := httpapi.Options{Service: svc, System: page{client: lite, http: systemClient(o), base: o.base}, BasePath: o.basePath, WWW: o.www, Wrap: wrap, Version: version, Started: time.Now(), DevClock: devClock, Links: linkReader,
		Journal: journal, Prefs: userPrefs, Bridges: bridges, Devices: devices}
	// the AI assistant: off (no request, nothing allocated) until a provider is set up
	backend := httpapi.NewAssistantBackend(ho)
	ho.Assistant = assistant.New(assistant.Options{Settings: assistant.OpenSettings(o.confDir, logf), Backend: backend, Installation: httpapi.Installation(backend),
		Applier: httpapi.NewAssistantApplier(ho), Links: httpapi.NewAssistantLinks(ho), Notes: assistant.OpenNotes(o.confDir, nil, logf),
		UserAgent: "lite-addon-logic/" + version, Log: logf})
	defer ho.Assistant.Close()
	h := httpapi.New(ho)
	l, err := addonkit.Listen(o.port, "")
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	// the devices area's event streams end at once when the server stops
	srv.RegisterOnShutdown(devices.Close)
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	logf("%s: serving %s on %s", version, o.basePath, l.Addr())
	if err := srv.Serve(l); err != nil && err != http.ErrServerClosed {
		return err
	}
	logf("stopping")
	writer.Close()
	sender.Close()
	<-saved
	if err := svc.Close(); err != nil {
		logf("the state could not be written: %v", err)
	}
	os.Stdout.Sync()
	return nil
}

// startDevices starts the devices area (decision D-129, ported from lite-addon-devices): the
// device model of every interface with the system's names, rooms and functions and the
// catalogue's pictures, kept in devices-cache.json across a restart; the metadata's writes with
// their undo; the settings, the function test, the delete and the exchange through the addon's
// pacer; the teach-in with the system's pairing explanations; the firmware batch and the heating
// groups through the system's API. stop ends the
// model and writes its cache.
func startDevices(o options, lite *litesource.Client, token addonkit.TokenSource, pacer *pace.Pacer, refs devapi.Refs, logf func(string, ...any)) (*devapi.Server, func()) {
	catalog := &devdb.Catalog{Base: o.web}
	model := dmodel.New(dmodel.Options{System: lite, Catalog: catalog, CacheFile: filepath.Join(o.confDir, "devices-cache.json"), Log: logf, Own: rpciface.Interface})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		model.Run(ctx)
	}()
	stop := func() {
		cancel()
		<-done
		if err := model.Save(); err != nil {
			logf("the device cache: %v", err)
		}
	}
	// the metadata's writes, and the undo of each for the notice that confirms it
	writer, undos := metawrite.New(o.base, token), &undo.Store{}
	sys := sysapi.New(o.base, token)
	return devapi.New(devapi.Options{
		Model: model, Images: catalog, Log: logf, Undos: undos, Refs: refs,
		Inbox:    &inbox.Inbox{W: writer, D: model, U: undos},
		Tester:   functest.Bound{Tester: &functest.Tester{C: lite, W: model, Pace: pacer}, D: model},
		Taxonomy: &taxonomy.Editor{W: writer, S: model, U: undos},
		Settings: &settings.Service{C: lite, Pace: pacer},
		TeachIn:  &teachin.Session{C: lite, P: sys, D: model},
		Removal:  &removal.Service{C: lite, D: model, Pace: pacer},
		Firmware: &firmware.Runner{C: lite, S: sys, D: model, T: model, Log: logf},
		Groups:   sys,
	}), stop
}

// tokenSource is the addon's own token, or the one of -token-file.
func tokenSource(o options) addonkit.TokenSource {
	if o.tokenFile != "" {
		return &addonkit.FileToken{Path: o.tokenFile}
	}
	return addonkit.AddonToken(o.id)
}

// systemClient speaks to the system's API with that token.
func systemClient(o options) *http.Client {
	return &http.Client{Transport: &addonkit.AuthTransport{Source: tokenSource(o)}, Timeout: 30 * time.Second}
}

// page answers the page's questions to the system: which devices exist, what they are called,
// and the ReGa database kept after the switch from a CCU.
type page struct {
	client *litesource.Client
	http   *http.Client
	base   string
}

// Channels lists every channel of every interface but the addon's own.
func (s page) Channels(ctx context.Context) (map[string]bool, error) {
	ifs, err := s.client.Interfaces(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, i := range ifs {
		if i.Name == rpciface.Interface {
			continue
		}
		devs, err := s.client.Devices(ctx, i.Name)
		if err != nil {
			continue // an interface that is down: its devices count as missing
		}
		for _, d := range devs {
			out[i.Name+"/"+d.Address] = true
		}
	}
	return out, nil
}

// Names answers the names the system has for the channels.
func (s page) Names(ctx context.Context, channels []string) (map[string]string, error) {
	names, err := s.client.Names(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, ch := range channels {
		if iface, addr, ok := strings.Cut(ch, "/"); ok {
			if n := names.Name(iface, addr); n != "" {
				out[ch] = n
			}
		}
	}
	return out, nil
}

// Devices and Params answer the editor's picker from the system's device lists, metadata and
// paramset descriptions.
func (s page) Devices(ctx context.Context, lang string) ([]system.Device, error) {
	return (&system.Catalog{Lite: s.client, Own: rpciface.Interface}).Devices(ctx, lang)
}

func (s page) Params(ctx context.Context, channels []string) (map[string][]system.Param, error) {
	return (&system.Catalog{Lite: s.client, Own: rpciface.Interface}).Params(ctx, channels)
}

// History reads the system's recorded history of a datapoint (the assistant's tool).
func (s page) History(ctx context.Context, iface, address, datapoint string) ([]httpapi.HistoryRow, error) {
	rows, err := s.client.History(ctx, iface, address, datapoint)
	if err != nil {
		return nil, err
	}
	out := make([]httpapi.HistoryRow, len(rows))
	for i, r := range rows {
		out[i] = httpapi.HistoryRow{TS: r.TS, Value: r.Value}
	}
	return out, nil
}

// Regadom reads the kept database.
func (s page) Regadom(ctx context.Context) (*regadom.Source, error) {
	return importer.FetchSystem(ctx, s.http, s.base)
}

// HasRegadom says whether the system keeps one: the route answers, and the body is not read.
func (s page) HasRegadom(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.base, "/")+importer.SystemPath, nil)
	if err != nil {
		return false
	}
	res, err := s.http.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

// programWriters answers the programs that write each channel, for the link list and the output view.
func programWriters(svc *service.Service) map[string][]links.ProgramRef {
	out := map[string][]links.ProgramRef{}
	for ch, list := range svc.ChannelWriters() {
		for _, w := range list {
			out[ch] = append(out[ch], links.ProgramRef{Key: w.Key, Name: w.Name})
		}
	}
	return out
}

// devTier attaches a session of the tier a request names in X-Logic-Dev-Tier (development only:
// the daemon serves it only without the session check); a request without it has no session,
// which the routes take as administer.
func devTier(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if t := addonkit.TierOf(r.Header.Get("X-Logic-Dev-Tier")); t != "" {
			r = addonkit.WithSession(r, &addonkit.SessionInfo{User: "dev-" + t, Level: addonkit.LevelOf(t, ""), Tier: t})
		}
		next.ServeHTTP(w, r)
	})
}

// usageSink adds the bridges' senders to the keys the programs' conditions name: the interface
// process keeps one count per datapoint, whoever uses it.
type usageSink struct {
	programs system.UsageSink
	bridges  interface{ UsedKeys() map[[3]string]int }
}

func (u usageSink) LineUses() map[model.Ref]int {
	out := map[model.Ref]int{}
	for r, n := range u.programs.LineUses() {
		out[r] = n
	}
	for k, n := range u.bridges.UsedKeys() {
		out[model.Ref{Interface: k[0], Address: k[1], Param: k[2]}] += n
	}
	return out
}
