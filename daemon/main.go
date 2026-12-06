package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// version is set by the release build via -X main.version.
var version = "dev"

func main() {
	listen := getenv("OHMYCLAWD_LISTEN", ":8787")
	token := getenv("OHMYCLAWD_TOKEN", "")
	role := getenv("OHMYCLAWD_ROLE", "hub")
	hubURL := getenv("OHMYCLAWD_HUB", "")
	machineID := getenv("OHMYCLAWD_MACHINE_ID", defaultMachineID())
	probeInterval := getenvDur("OHMYCLAWD_PROBE_INTERVAL", 60*time.Second)
	pushInterval := getenvDur("OHMYCLAWD_PUSH_INTERVAL", 10*time.Second)
	credsPath := os.Getenv("OHMYCLAWD_CREDS_PATH")
	anthropicURL := getenv("OHMYCLAWD_ANTHROPIC_URL", "https://api.anthropic.com/v1/messages")
	fakeMode := flag.Bool("fake", false, "serve a scripted Usage curve, no Anthropic calls")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("ohmyclawd-daemon " + version)
		return
	}

	loadFileCreds := LoadDefaultCreds
	if credsPath != "" {
		loadFileCreds = func() (*Creds, error) { return LoadCreds(credsPath) }
	}
	loadProbeCreds := func() (*Creds, string, error) { return LoadProbeCreds(loadFileCreds) }

	switch role {
	case "hub", "agent":
	default:
		log.Fatalf("invalid OHMYCLAWD_ROLE %q: use hub or agent", role)
	}
	if role == "agent" && hubURL == "" {
		log.Fatalf("OHMYCLAWD_ROLE=agent needs OHMYCLAWD_HUB=<url>")
	}

	tmux := NewTmuxWatcher()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go tmux.Run(ctx)

	if role == "agent" {
		log.Printf("ohmyclawd-daemon agent %q pushing to %s every %s", machineID, hubURL, pushInterval)
		go RunPush(ctx, &Pusher{
			HubURL:    hubURL,
			Token:     token,
			MachineID: machineID,
			Interval:  pushInterval,
			HTTP:      &http.Client{Timeout: 30 * time.Second},
			Backoff:   DefaultPushBackoff,
			Counts:    func() (int, int) { return tmux.Sessions(), tmux.Waiting() },
		})
		waitForSignal(cancel)
		return
	}

	state := NewState()
	metrics := NewMetrics()
	fleet := NewFleet(time.Now)
	handler := NewHandler(state, metrics, fleet, time.Now, token)

	go RunLocalReport(ctx, tmux, fleet, machineID, pushInterval)

	if *fakeMode {
		go runFake(ctx, state)
		log.Printf("ohmyclawd-daemon listening on %s (fake mode)", listen)
	} else {
		creds, source, err := loadProbeCreds()
		if err != nil {
			log.Fatalf("credentials: %v", err)
		}
		log.Printf("loaded OAuth token from %s", source)
		prober := &Prober{
			URL:   anthropicURL,
			Token: creds.AccessToken,
			HTTP:  &http.Client{Timeout: 30 * time.Second},
		}
		cfg := LoopConfig{
			Base:        probeInterval,
			RateLimited: 5 * time.Minute,
			Logf:        log.Printf,
			Backoff:     []time.Duration{60 * time.Second, 120 * time.Second, 240 * time.Second, 480 * time.Second, 600 * time.Second},
			ReloadCreds: func() (*Creds, error) {
				c, source, err := loadProbeCreds()
				if err != nil {
					return nil, err
				}
				if c.ExpiresAt > 0 && time.UnixMilli(c.ExpiresAt).Before(time.Now()) {
					// The hub only reads the login. Claude Code refreshes it, so two
					// processes never race to rotate the same refresh token.
					log.Printf("%s holds an expired access token; waiting for Claude Code to refresh it", source)
				}
				return c, nil
			},
		}
		go RunLoop(ctx, prober, state, metrics, cfg)
		log.Printf("ohmyclawd-daemon hub listening on %s (probing %s every %s)", listen, anthropicURL, probeInterval)
	}

	srv := &http.Server{Addr: listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	waitForSignal(cancel)
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
}

func waitForSignal(cancel context.CancelFunc) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Println("shutting down")
	cancel()
}

func defaultMachineID() string {
	if h, err := os.Hostname(); err == nil {
		return h
	}
	return "unknown"
}

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func getenvDur(k string, d time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if dur, err := time.ParseDuration(v); err == nil {
			return dur
		}
	}
	return d
}
