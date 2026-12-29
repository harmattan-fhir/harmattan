package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/live"
	"github.com/harmattan-fhir/harmattan/internal/report"
)

// liveServe checks records passing between systems. Its log is one JSON object a line, on standard output.
func liveServe(args []string, out, errs io.Writer, s report.Style) int {
	fs := flags("live")
	listen := fs.String("listen", "127.0.0.1:4890", "")
	cert, private := fs.String("tls-cert", "", ""), fs.String("tls-key", "", "")
	plain := fs.Bool("plain-http", false, "")
	atOnce := fs.Int("at-once", min(4, runtime.GOMAXPROCS(0)), "")
	if rest, err := parse(fs, args); err != nil {
		return stop(errs, err)
	} else if len(rest) > 0 || *atOnce < 1 || *atOnce > 1000 {
		return stop(errs, errors.New("use harmattan live --listen 127.0.0.1:4890"))
	}
	if err := protected(*listen, *cert, *private, *plain); err != nil {
		return stop(errs, err)
	}
	key, err := secret("HARMATTAN_KEY")
	if err != nil {
		return stop(errs, err)
	}
	e, err := load(errs, s)
	if err != nil {
		return stop(errs, err)
	}
	log := slog.New(slog.NewJSONHandler(out, nil))
	h, err := live.Handler(live.Config{Version: version, Engine: e, Key: key, AtOnce: *atOnce, Log: log, Clock: time.Now})
	if err != nil {
		return stop(errs, err)
	}
	l, err := net.Listen("tcp", *listen)
	if err != nil {
		return stop(errs, fmt.Errorf("cannot listen on %s", intake.Clean(*listen)))
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 75 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10,
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn)}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		end, stopped := context.WithTimeout(context.Background(), 30*time.Second) // let checks in progress finish
		defer stopped()
		_ = srv.Shutdown(end)
	}()
	fmt.Fprintln(errs, "A clinician has not reviewed the Nigerian rules yet. Do not let an answer decide care.")
	log.Info("ready", "listen", l.Addr().String(), "tls", *cert != "", "version", version, "rules", e.Pack.Title(), "rules_id", e.Pack.ID())
	if *cert != "" {
		err = srv.ServeTLS(l, *cert, *private)
	} else {
		err = srv.Serve(l)
	}
	if !errors.Is(err, http.ErrServerClosed) {
		return stop(errs, errors.New("the service stopped: check the certificate and key files"))
	}
	<-done
	log.Info("stopped")
	return passed
}

// protected refuses to open an address to a network without encryption, unless told something else provides it.
func protected(listen, cert, private string, plain bool) error {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return errors.New("write --listen as address:port, such as 127.0.0.1:4890")
	}
	if (cert == "") != (private == "") {
		return errors.New("--tls-cert and --tls-key go together")
	}
	ip := net.ParseIP(host)
	if cert == "" && !plain && host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("health records need protection on a network. Give --tls-cert and --tls-key, or add --plain-http if something in front already does this")
	}
	return nil
}

// secret reads a value from NAME, or from the file NAME_FILE points to, as containers prefer.
func secret(name string) (string, error) {
	if path := os.Getenv(name + "_FILE"); path != "" {
		f, err := os.Open(path)
		if err != nil {
			return "", fmt.Errorf("cannot open the file named in %s_FILE", name)
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, 4096))
		if err != nil {
			return "", fmt.Errorf("cannot read the file named in %s_FILE", name)
		}
		return strings.TrimSpace(string(raw)), nil
	}
	if v := os.Getenv(name); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("set %s or %s_FILE to a secret key of at least %d characters", name, name, live.MinKey)
}

// ping asks a running service if it is well. The container has no other program that could.
func ping(args []string, out, errs io.Writer) int {
	if len(args) != 1 {
		return stop(errs, errors.New("use harmattan ping http://127.0.0.1:4890/health"))
	}
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get(args[0])
	if err != nil {
		return stop(errs, errors.New("nothing answered there"))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return stop(errs, fmt.Errorf("it answered with status %d", res.StatusCode))
	}
	fmt.Fprintln(out, "ok")
	return passed
}
