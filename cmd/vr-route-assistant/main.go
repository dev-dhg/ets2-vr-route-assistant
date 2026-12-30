package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	webview "github.com/jchv/go-webview2"

	vrassistant "vr-route-assistant"
	"vr-route-assistant/internal/config"
	"vr-route-assistant/internal/guidance"
	"vr-route-assistant/internal/mapdata"
	"vr-route-assistant/internal/server"
	"vr-route-assistant/internal/setup"
	"vr-route-assistant/internal/telemetry"
	"vr-route-assistant/internal/tts"
	"vr-route-assistant/internal/version"
)

func main() {
	headless := flag.Bool("headless", false, "Run without opening the WebView window")
	port := flag.Int("port", 0, "HTTP port on 127.0.0.1 (0 for random free port)")
	udpAddr := flag.String("udp", telemetry.DefaultUDPAddr, "UDP listen address for VRVoiceAssistant")
	httpFallback := flag.String("http-fallback", telemetry.DefaultHTTPURL, "Fallback HTTP telemetry URL")
	mapDirFlag := flag.String("map-data", "", "Path to extracted map folder (map-data)")
	piperDirFlag := flag.String("piper-dir", "", "Path to Piper TTS folder (.local/piper or ./piper)")
	configFlag := flag.String("config", "", "Path to config.json (defaults to %APPDATA%\\VRRouteAssistant\\config.json)")
	noTTS := flag.Bool("no-tts", false, "Disable OS speech output (useful for tests)")
	flag.Parse()

	cfgStore := config.Load(*configFlag)
	cur := cfgStore.Get()

	var speaker tts.Speaker
	var reloadPiper func(string)
	if *noTTS {
		speaker = tts.NoopSpeaker{}
	} else {
		cs := tts.NewCompositeSpeaker(*piperDirFlag)
		speaker = cs
		reloadPiper = cs.ReloadPiper
	}
	defer speaker.Close()

	maps := mapdata.NewStore()
	configuredMap := *mapDirFlag
	if configuredMap == "" {
		configuredMap = cur.MapDataDir
	}
	resolvedMap := mapdata.DiscoverDataDir(configuredMap)
	if resolvedMap != "" {
		maps.LoadAsync(resolvedMap)
	}

	mapProc := setup.NewMapProcessor(func(outDir string) {
		maps.LoadAsync(outDir)
	})
	piperDL := setup.NewPiperDownloader(func(piperDir string) {
		if reloadPiper != nil {
			reloadPiper(piperDir)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	receiver := telemetry.NewReceiver(*udpAddr, *httpFallback)
	receiver.Run(ctx)

	demo := telemetry.NewDemoDriver()
	engine := guidance.NewEngine(cfgStore, maps, speaker)

	uiSub, err := vrassistant.UI()
	if err != nil {
		log.Fatalf("embed ui: %v", err)
	}
	app := server.New(cfgStore, maps, engine, speaker, receiver, demo, mapProc, piperDL, uiSub)
	engine.SetOnSpeak(app.Broadcast)

	// Main guidance & UI broadcast loop (4 Hz).
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				snap, ok := demo.Sample(now)
				if !ok {
					snap = receiver.Latest(now)
				}
				engine.Update(snap, now)
				app.Broadcast()
			}
		}
	}()

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	httpSrv := &http.Server{Handler: app.Handler()}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("http server error: %v", err)
		}
	}()
	defer func() {
		shutdownCtx, c := context.WithTimeout(context.Background(), 2*time.Second)
		defer c()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	url := "http://" + ln.Addr().String()
	appVer := version.String()
	log.Printf("VR Route Assistant v%s listening at %s (mapDir=%q)", appVer, url, resolvedMap)

	if *headless {
		fmt.Println("LISTENING " + url)
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		return
	}

	w := webview.New(false)
	if w == nil {
		log.Fatalf("failed to create WebView2 window (ensure Edge WebView2 runtime is installed)")
	}
	defer w.Destroy()
	w.SetTitle(fmt.Sprintf("VR Route Assistant v%s", appVer))
	w.SetSize(460, 680, webview.HintNone)
	w.Navigate(url)
	w.Run()
}
