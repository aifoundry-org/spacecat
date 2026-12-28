// Command spacecat is both ends of the host's page-sharing service.
// `spacecat serve` is the service: agents publish pages to it over a Unix
// socket, and people read and comment on them in a browser, over the
// tailnet. Every other command is the client agents and people run.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn"
	"tailscale.com/tsnet"

	"github.com/aifoundry-org/spacecat"
	"github.com/aifoundry-org/spacecat/client"
)

type devFlags []string

func (d *devFlags) String() string     { return strings.Join(*d, ",") }
func (d *devFlags) Set(v string) error { *d = append(*d, v); return nil }

type config struct {
	dir, socket, baseURL string
	tailnet              bool
	dev                  []string // ADDR=USER
}

func main() {
	if len(os.Args) < 2 || os.Args[1] != "serve" {
		os.Exit(spacecat.Main(os.Args[1:]))
	}
	var cfg config
	fs := flag.NewFlagSet("spacecat serve", flag.ExitOnError)
	fs.StringVar(&cfg.dir, "dir", "", "state directory (required)")
	fs.StringVar(&cfg.socket, "socket", client.DefaultSocket, "Unix socket the agents of this host talk to")
	fs.BoolVar(&cfg.tailnet, "tailnet", false, "serve browsers on the tailnet, as node spacecat-<host>")
	fs.StringVar(&cfg.baseURL, "base-url", "", "address browsers use, when not on the tailnet")
	fs.Var((*devFlags)(&cfg.dev), "dev", "ADDR=USER: serve browsers on ADDR without TLS, every request acting as USER (testing only; repeatable)")
	fs.Parse(os.Args[2:])
	if cfg.dir == "" {
		fs.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	svc, err := start(ctx, cfg)
	if err == nil {
		err = svc.wait()
	}
	if err != nil {
		log.Fatal("spacecat: ", err)
	}
}

// setupHint is what each user does once the service runs.
const setupHint = "then each user of this machine runs `spacecat setup` (so @shelley comments reach their Shelley) and `spacecat link` (to tie their browser to their account)"

// service is a started daemon.
type service struct {
	dev  []string     // where each -dev door listens
	wait func() error // returns when ctx ends or a door fails; releases everything
}

// start opens the store and every door, and returns once they listen.
func start(ctx context.Context, cfg config) (_ *service, err error) {
	store, err := spacecat.OpenStore(ctx, cfg.dir)
	if err != nil {
		return nil, err
	}
	var doors []net.Listener
	closeAll := func() {
		for _, ln := range doors {
			ln.Close()
		}
		store.Close()
	}
	defer func() {
		if err != nil {
			closeAll()
		}
	}()
	var base atomic.Pointer[string]
	base.Store(&cfg.baseURL)
	srv := spacecat.NewServer(store, func() string { return *base.Load() })
	errc := make(chan error, 2+len(cfg.dev))

	if err := os.Remove(cfg.socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	ln, err := net.Listen("unix", cfg.socket)
	if err != nil {
		return nil, err
	}
	doors = append(doors, ln)
	if err := os.Chmod(cfg.socket, 0o666); err != nil {
		return nil, err
	}
	go func() { errc <- srv.ServeSocket(ln) }()
	log.Printf("agents: %s", cfg.socket)
	log.Print(setupHint)

	svc := &service{}
	for _, d := range cfg.dev {
		addr, name, ok := strings.Cut(d, "=")
		if !ok {
			return nil, fmt.Errorf("-dev wants ADDR=USER, got %q", d)
		}
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return nil, err
		}
		doors = append(doors, ln)
		svc.dev = append(svc.dev, ln.Addr().String())
		if srv.GitBase == nil {
			// Programs here reach this door, whatever browsers go through.
			host, port, _ := net.SplitHostPort(ln.Addr().String())
			if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() {
				host = "localhost"
			}
			local := "http://" + net.JoinHostPort(host, port)
			srv.GitBase = func() string { return local }
		}
		h := srv.Handler(true, func(*http.Request) (spacecat.Viewer, error) { return spacecat.Viewer{Name: name}, nil })
		go func() { errc <- http.Serve(ln, h) }()
		log.Printf("dev: http://%s as %s", ln.Addr(), name)
	}

	if cfg.tailnet {
		go func() { errc <- serveTailnet(ctx, filepath.Join(cfg.dir, "tsnet"), srv, &base) }()
	}
	svc.wait = func() error {
		defer closeAll()
		select {
		case <-ctx.Done():
			return nil
		case err := <-errc:
			return err
		}
	}
	return svc, nil
}

// tailnetViewer says who a tailnet connection is: a person, never a tagged
// device, and the UNIX user their login is linked to when it is.
func tailnetViewer(ctx context.Context, srv *spacecat.Server, who *apitype.WhoIsResponse) (spacecat.Viewer, error) {
	if who.Node == nil || who.UserProfile == nil || who.UserProfile.LoginName == "" || who.Node.IsTagged() {
		return spacecat.Viewer{}, errors.New("only devices signed in as a person can open shared pages")
	}
	return srv.Resolve(ctx, who.UserProfile.LoginName)
}

// serveTailnet runs the browsers' door: a tsnet node, with every request
// attributed to the tailnet user the connection comes from.
func serveTailnet(ctx context.Context, dir string, srv *spacecat.Server, base *atomic.Pointer[string]) error {
	// The node must be logged in by a person, once; an auth key in the
	// environment would join it to whatever tailnet the key is for.
	for _, k := range []string{"TS_AUTHKEY", "TS_AUTH_KEY", "TS_CLIENT_SECRET", "TS_CLIENT_ID", "TS_ID_TOKEN", "TS_AUDIENCE"} {
		os.Unsetenv(k)
	}
	host, err := os.Hostname()
	if err != nil {
		return err
	}
	host, _, _ = strings.Cut(host, ".")
	ts := &tsnet.Server{Dir: dir, Hostname: "spacecat-" + host, Logf: func(string, ...any) {}, UserLogf: log.Printf}
	defer ts.Close()
	lc, err := ts.LocalClient()
	if err != nil {
		return err
	}
	handler := srv.Handler(true, func(r *http.Request) (spacecat.Viewer, error) {
		who, err := lc.WhoIs(r.Context(), r.RemoteAddr)
		if err != nil {
			return spacecat.Viewer{}, err
		}
		return tailnetViewer(r.Context(), srv, who)
	})
	errc := make(chan error, 1)
	var listening bool
	var lastURL string
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		st, err := lc.StatusWithoutPeers(ctx)
		if err != nil {
			return err
		}
		if st.BackendState == ipn.NeedsLogin.String() {
			if st.AuthURL == "" {
				if err := lc.StartLoginInteractive(ctx); err != nil {
					return err
				}
			} else if st.AuthURL != lastURL {
				lastURL = st.AuthURL
				log.Printf("to put the share service on your tailnet, open %s; %s", st.AuthURL, setupHint)
			}
		}
		if st.BackendState == ipn.Running.String() && !listening {
			ln, err := ts.ListenTLS("tcp", ":443")
			if err != nil {
				return err
			}
			domain := ts.CertDomains()[0]
			if _, _, err := lc.CertPair(ctx, domain); err != nil {
				return fmt.Errorf("getting the HTTPS certificate: %w", err)
			}
			u := "https://" + domain
			base.Store(&u)
			listening = true
			log.Printf("browsers: %s", u)
			go func() { errc <- http.Serve(ln, handler) }()
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-errc:
			return err
		case <-tick.C:
		}
	}
}
