package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/mark"
	"github.com/harmattan-fhir/harmattan/internal/receive"
	"github.com/harmattan-fhir/harmattan/internal/report"
)

// behind reads the address of the test system that requests pass on to. Without one it gives nil.
func behind(address string, sure bool) (*url.URL, error) {
	if address == "" {
		return nil, nil
	}
	if !sure {
		return nil, errors.New("this passes requests on to that system. Never use a live system. If it is a test system, add --test-system")
	}
	u, err := url.Parse(strings.TrimSuffix(address, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return nil, errors.New("write --in-front-of as an address such as http://localhost:8080/fhir, without a password in it")
	}
	return u, nil
}

// receiveServe runs the practice server until it is stopped. "receive" then reports what the software sent;
// "practice" opens the control page, refuses wrong records, and can stand in front of another test system.
func receiveServe(cmd string, args []string, out, errs io.Writer, s report.Style) int {
	fs := flags(cmd)
	practice := cmd == "practice"
	listen, host := fs.String("listen", "127.0.0.1:4895", ""), fs.String("page-host", "", "")
	asJSON, html, junit, front, sure := new(bool), new(string), new(string), new(string), new(bool)
	if practice {
		front, sure = fs.String("in-front-of", "", ""), fs.Bool("test-system", false, "")
	} else {
		asJSON, html, junit = fs.Bool("json", false, ""), fs.String("html", "", ""), fs.String("junit", "", "")
	}
	if rest, err := parse(fs, args); err != nil {
		return stop(errs, err)
	} else if len(rest) > 0 {
		return stop(errs, fmt.Errorf("use harmattan %s --listen 127.0.0.1:4895", cmd))
	}
	where, _, err := net.SplitHostPort(*listen)
	if err != nil {
		return stop(errs, errors.New("write --listen as address:port, such as 127.0.0.1:4895"))
	}
	o := receive.Options{Strict: practice}
	if o.Front, err = behind(*front, *sure); err != nil {
		return stop(errs, err)
	}
	e, err := load(errs, s)
	if err != nil {
		return stop(errs, err)
	}
	l, err := net.Listen("tcp", *listen)
	if err != nil {
		return stop(errs, fmt.Errorf("cannot listen on %s", intake.Clean(*listen)))
	}
	if *host != "" {
		o.Hosts = append(o.Hosts, *host)
	}
	run := receive.New(version, e, o, time.Now())
	run.Log = errs
	srv := &http.Server{Handler: run.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		end, stopped := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopped()
		_ = srv.Shutdown(end)
	}()
	reach := "Point your test software at http://<this machine>:%d/fhir"
	if ip := net.ParseIP(where); where == "localhost" || (ip != nil && ip.IsLoopback()) {
		reach = "Point your test software at http://localhost:%d/fhir\nFor a phone or another device, start again with --listen 0.0.0.0:4895."
	}
	port := l.Addr().(*net.TCPAddr).Port
	page, end := "", "Press Ctrl+C for the report."
	if practice {
		page, end = "/practice.html", "Press Ctrl+C to stop. Everything it holds is then forgotten."
	}
	if style(errs) {
		mark.Banner(errs, true, version)
	}
	fmt.Fprintf(errs, "%s is ready. Open http://localhost:%d%s on this machine.\n"+reach+"\n%s\n", s.Brand("Harmattan"), port, page, port, end)
	if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return stop(errs, err)
	}
	<-done
	if practice {
		return passed
	}
	return finish(run.Report(), *asJSON, *html, *junit, out, errs, s)
}
