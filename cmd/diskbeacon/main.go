package main

import (
	"context"
	"diskbeacon"
	"diskbeacon/internal/beacon"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	conf := flag.String("config", "", "configuration file (defaults to diskbeacon.json)")
	systemFolders := flag.Bool("system-folders", false, "include approved local shares on the system drive in the reader")
	folders := flag.Bool("folder-insights", false, "allow on-demand data drive metadata reports in the isolated reader")
	refreshMounts := flag.Bool("refresh-mounts", false, "allow the isolated reader to refresh private Docker binds")
	reader := flag.Bool("host-reader", false, "serve local host capacity requests only")
	readerHealth := flag.Bool("reader-health", false, "check the isolated reader")
	automatic := flag.Bool("host-discovery", false, "discover capacity through the isolated host reader")
	var pairing string
	flag.Func("setup-volume", "private directory for a temporary Portainer setup code", func(value string) error {
		if pairing != "" || value != beacon.PortainerSetupDir {
			return fmt.Errorf("use the dedicated Portainer setup volume")
		}
		pairing = value
		return nil
	})
	pairCode := flag.Bool("pair-code", false, "show the temporary setup code in a private interactive console")
	waitCode := flag.Bool("pair-code-wait", false, "show the private setup code until Enter or two minutes")
	var verifier string
	flag.Func("setup-sha256", "offline installer setup verifier for host discovery", func(value string) error {
		if verifier != "" || len(value) != 64 {
			return fmt.Errorf("provide one setup verifier")
		}
		verifier = value
		return nil
	})
	var discovery string
	flag.Func("discover-root", "look for mounted filesystems below this dedicated directory", func(value string) error {
		if discovery != "" || value == "" {
			return fmt.Errorf("provide one discovery directory")
		}
		discovery = value
		return nil
	})
	single := flag.String("single-volume", "", "monitor just this absolute mount point instead of reading a configuration file")
	server := flag.String("server", "Home NAS", "server label for single-volume mode")
	drive := flag.String("drive", "Data", "drive label for single-volume mode")
	addr := flag.String("listen", "127.0.0.1:8787", "HTTP listen address")
	dir, explicitDir := "data", false
	flag.Func("data", "private local state directory (default data)", func(value string) error {
		if explicitDir || strings.TrimSpace(value) == "" {
			return fmt.Errorf("provide one nonempty state directory")
		}
		dir, explicitDir = value, true
		return nil
	})
	key := flag.String("key-file", "", "pre-provisioned first-run code file")
	resetPassword := flag.Bool("reset-password-stdin", false, "replace the existing password from a private pipe with the server stopped")
	showCode := flag.Bool("setup-code", false, "print the initial code from the private data directory")
	ro := flag.Bool("read-only", false, "local read-only dashboard without accounts, database or integrations")
	version := flag.Bool("version", false, "print build version")
	health := flag.Bool("health", false, "check local container liveness")
	flag.Parse()
	// Do not print a code or update a different administrator after flag
	// parsing stopped at an accidental positional argument.
	if flag.NArg() != 0 {
		log.Fatal("unexpected positional argument, use -help for supported flags")
	}
	if *reader || *readerHealth || *refreshMounts || *folders || *systemFolders {
		flags := 1
		if *refreshMounts && *reader {
			flags++
		}
		if *folders && *reader {
			flags++
		}
		if *systemFolders && *reader && *folders {
			flags++
		}
		if *systemFolders && (!*reader || !*folders) || flag.NFlag() != flags || (*refreshMounts || *folders) && !*reader {
			log.Fatal("use reader flags alone")
		}
		if *readerHealth {
			if !beacon.ReaderHealthy() {
				os.Exit(1)
			}
			return
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if beacon.ServeHostReader(ctx, *refreshMounts, *folders, *systemFolders) != nil {
			log.Fatal("Unable to start private storage reader")
		}
		return
	}
	if *pairCode || *waitCode {
		if flag.NFlag() != 1 {
			log.Fatal("use one private console command alone")
		}
		code, err := beacon.PortainerCode()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(code)
		if *waitCode {
			fmt.Fprintln(os.Stderr, "Copy the line above privately. Press Enter to close. This window closes within two minutes.")
			beacon.WaitPairConsole(code)
		}
		return
	}
	if *automatic || verifier != "" || pairing != "" {
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "host-discovery", "setup-sha256", "setup-volume", "listen", "data":
			default:
				log.Fatal("use host discovery with private state and no other storage modes")
			}
		})
		if !*automatic {
			log.Fatal("installer requires host discovery")
		}
		if pairing != "" && (verifier != "" || dir != "/data/state") {
			log.Fatal("use the private setup volume with /data/state and no other setup method")
		}
	}
	if (*version || *health) && flag.NFlag() != 1 {
		log.Fatal("use -version or -health alone")
	}
	if *resetPassword || *showCode {
		commands := flag.NFlag()
		if explicitDir {
			commands--
		}
		if commands != 1 {
			log.Fatal("use only -data and one maintenance command")
		}
	}
	if *version {
		fmt.Println(diskbeacon.Version())
		return
	}
	if *resetPassword {
		info, e := os.Stdin.Stat()
		if e != nil || info.Mode()&os.ModeCharDevice != 0 {
			log.Fatal("use a private pipe and an existing -data directory with DiskBeacon stopped")
		}
		// Up to 128 four-byte code points plus one line ending. Never echo input.
		b, e := io.ReadAll(io.LimitReader(os.Stdin, 515))
		if e != nil || len(b) > 514 {
			log.Fatal("invalid password input")
		}
		pass := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
		_, e = beacon.ResetPassword(dir, pass)
		if e != nil {
			log.Fatal(e)
		}
		fmt.Println("Password updated. Restart DiskBeacon to sign in.")
		return
	}
	if *showCode {
		code, e := beacon.SetupCode(dir)
		if e != nil {
			log.Fatal(e)
		}
		fmt.Println(code)
		return
	}
	if *health {
		c := http.Client{Timeout: 2 * time.Second}
		r, e := c.Get("http://127.0.0.1:8787/healthz")
		if e != nil || r.StatusCode != 200 {
			os.Exit(1)
		}
		r.Body.Close()
		return
	}
	host, _, e := net.SplitHostPort(*addr)
	if e != nil || net.ParseIP(host) == nil {
		log.Fatal("use a literal listen IP and port")
	}
	if *ro {
		if !net.ParseIP(host).IsLoopback() {
			log.Fatal("read-only mode requires loopback")
		}
		dir = ""
	}
	var c beacon.Config
	if *single != "" {
		if *conf != "" {
			log.Fatal("choose either -config or -single-volume")
		}
		c = beacon.Config{Server: *server, Volumes: []beacon.Volume{{ID: "data", Name: *drive, Path: *single, RequireMount: true}}}
	} else if !*automatic {
		if *conf == "" {
			*conf = "diskbeacon.json"
		}
		c, e = beacon.ReadConfig(*conf)
		if e != nil {
			log.Fatal(e)
		}
	}
	var a *beacon.App
	if pairing != "" {
		a, e = beacon.NewPairedHost(dir, diskbeacon.Version(), pairing)
	} else if *automatic {
		a, e = beacon.NewHost(dir, diskbeacon.Version(), verifier)
	} else if discovery != "" {
		a, e = beacon.NewWithDiscovery(c, dir, *key, diskbeacon.Version(), discovery)
	} else {
		a, e = beacon.New(c, dir, *key, diskbeacon.Version())
	}
	if e != nil {
		log.Fatal(e)
	}
	ln, e := net.Listen("tcp", *addr)
	if e != nil {
		a.Close()
		log.Fatal(e)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	srv := http.Server{Handler: a, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 32768}
	a.TrackPrivateAccess(&srv)
	a.Start()
	log.Printf("DiskBeacon %s listening on %s", diskbeacon.Version(), ln.Addr())
	if pairing != "" {
		log.Print("For first setup, open DiskBeacon and follow Where do I find my code? In Portainer, browse the setup volume or use Console with custom command /diskbeacon -pair-code-wait as 65532:65532. Codes expire after 15 minutes.")
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case <-ctx.Done():
		shutdown, end := context.WithTimeout(context.Background(), 5*time.Second)
		defer end()
		if srv.Shutdown(shutdown) != nil {
			srv.Close()
		}
	case err := <-done:
		log.Printf("HTTP server stopped: %v", err)
	}
	a.Close()
}
