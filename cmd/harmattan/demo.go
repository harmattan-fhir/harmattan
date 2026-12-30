package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/clinic"
	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/web"
)

// demoPages serves the demo clinic and its exchange. Nothing is started before the first visit.
func demoPages(ctx context.Context, e *engine.Engine, front *url.URL, log io.Writer) http.Handler {
	pages := sync.OnceValues(func() (http.Handler, error) {
		c, err := clinic.Open(ctx, version, e, web.DemoMenu, front, log)
		if err != nil {
			return nil, err
		}
		mux := http.NewServeMux()
		mux.Handle("/clinic/", http.StripPrefix("/clinic", c.Page(web.DemoMenu("clinic", "../"))))
		mux.Handle("/exchange/", http.StripPrefix("/exchange", c.Exchange()))
		return mux, nil
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, err := pages()
		if err != nil {
			web.Fail(w, http.StatusInternalServerError, "The demo clinic could not start: "+err.Error()+".")
			return
		}
		h.ServeHTTP(w, r)
	})
}

// demo opens the clinic beside the checker, or plays all of it once and says how it went.
func demo(args []string, out, errs io.Writer, s report.Style) int {
	fs := flags("demo")
	port, inside := fs.Uint("port", 4880, ""), fs.Bool("in-container", false, "")
	check, asJSON := fs.Bool("check", false, ""), fs.Bool("json", false, "")
	to, sure := fs.String("in-front-of", "", ""), fs.Bool("test-system", false, "")
	if rest, err := parse(fs, args); err != nil {
		return stop(errs, err)
	} else if len(rest) > 0 || *port > 65535 || (*asJSON && !*check) {
		return stop(errs, errors.New("use harmattan demo, or harmattan demo --check --json"))
	}
	front, err := behind(*to, *sure)
	if err != nil {
		return stop(errs, err)
	} else if front != nil && *check {
		return stop(errs, errors.New("--check plays against Harmattan's own exchange. Open the page to send to your test system"))
	}
	if !*check {
		return open(page{cmd: "demo", port: *port, inside: *inside, path: "/clinic/", front: front}, out, errs, s)
	}
	e, err := load(errs, s)
	if err != nil {
		return stop(errs, err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	ctx, end := context.WithTimeout(ctx, 5*time.Minute)
	defer end()
	c, err := clinic.Open(ctx, version, e, web.DemoMenu, nil, errs)
	if err != nil {
		return stop(errs, err)
	}
	defer c.Close()
	all, err := c.Play(ctx)
	if err != nil {
		return stop(errs, err)
	}
	right := 0
	for _, r := range all {
		if r.Pass {
			right++
		}
	}
	if *asJSON {
		j := json.NewEncoder(out)
		j.SetIndent("", "  ")
		err = j.Encode(map[string]any{"schemaVersion": 1, "tool": "harmattan " + version, "rules": e.Pack.Title(), "rulesId": e.Pack.ID(), "passed": right, "total": len(all), "results": all})
	} else {
		for _, r := range all {
			word := map[bool]string{true: "Pass", false: "Fail"}[r.Pass]
			fmt.Fprintf(out, "%s  %s\n", word, r.What)
			if !r.Pass {
				fmt.Fprintf(out, "      It ended as %s, %s. %s\n", r.State, r.Answer, strings.Join(r.Rules, ", "))
			}
		}
		_, err = fmt.Fprintf(out, "\n%d of %d went as expected.\n", right, len(all))
	}
	if err != nil {
		return stop(errs, err)
	}
	if right < len(all) {
		return problems
	}
	return passed
}
