// Command site writes Harmattan's public website as plain files, or shows it on this computer.
// It is for the people who publish the site; nothing here goes into the harmattan program or uploads anything.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/changes"
	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/insights"
	"github.com/harmattan-fhir/harmattan/internal/look"
	"github.com/harmattan-fhir/harmattan/internal/plans"
	"github.com/harmattan-fhir/harmattan/internal/site"
)

func main() {
	log.SetFlags(0)
	base := flag.String("base", "https://harmattan-fhir.github.io/harmattan", "the public address")
	source := flag.String("source", "", "where the code is, once it is public")
	out := flag.String("out", "public", "the folder to write; it must be new or empty")
	card := flag.String("card", "brand/social/card-1200x630.png", "the picture shown when a page is shared")
	screens := flag.String("screens", "brand/screens", "the folder of product pictures")
	proof := flag.String("proof", "", "with -show only: a JSON file of logos, numbers and quotes to try on the home page")
	show := flag.String("show", "", "show the site at this address, such as 127.0.0.1:4888, and write nothing")
	flag.Parse()
	at, err := url.Parse(*base)
	if err != nil || at.Scheme != "https" || at.Host == "" || strings.HasSuffix(at.Path, "/") {
		log.Fatal("write -base as https and an address, with no slash at the end")
	}
	var said *site.Proof
	if *proof != "" {
		if *show == "" {
			log.Fatal("-proof is for looking, with -show")
		}
		b, err := os.ReadFile(*proof)
		if err != nil {
			log.Fatal(err)
		}
		if err := json.Unmarshal(b, &said); err != nil {
			log.Fatalf("%s: %v", *proof, err)
		}
	}
	pictures := map[string][]byte{}
	for _, name := range site.Screens {
		b, err := os.ReadFile(filepath.Join(*screens, name))
		if err != nil {
			log.Fatal(err)
		}
		pictures[name] = b
	}
	e, err := engine.Load()
	if err != nil {
		log.Fatal(err)
	}
	written, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		log.Fatal(err)
	}
	news, err := changes.Parse(string(written))
	if err != nil {
		log.Fatal(err)
	}
	written, err = os.ReadFile("ROADMAP.md")
	if err != nil {
		log.Fatal(err)
	}
	next, err := plans.Parse(string(written))
	if err != nil {
		log.Fatal(err)
	}
	articles, err := insights.Read(os.DirFS("insights"))
	if err != nil {
		log.Fatal(err)
	}
	people := map[string][]byte{}
	for _, a := range articles {
		for _, p := range a.By {
			if p.Picture != "" {
				if people[p.Picture], err = os.ReadFile("insights/people/" + p.Picture); err != nil {
					log.Fatal(err)
				}
			}
		}
	}
	s := site.Site{Engine: e, Insights: articles, People: people, Version: news[0].Version, Changes: news, Roadmap: next, Base: *base, Source: *source, Proof: said, Pictures: pictures, Menu: site.Menu, Side: func(root string) []look.Link {
		start := look.Link{Text: "Get started", Href: root + "docs/start", Here: *source == ""}
		if *source == "" {
			return []look.Link{start}
		}
		return []look.Link{start, {Text: "Star", Href: *source, Repo: true}}
	}}
	if *base == official {
		s.Catalog = official + "/" + catalog
	}
	files, err := s.Public()
	if err != nil {
		log.Fatal(err)
	}
	if files["card.png"], err = os.ReadFile(*card); err != nil {
		log.Fatal(err)
	}
	server, err := os.ReadFile("server.json")
	if err != nil {
		log.Fatal(err)
	}
	if err := found(files, *base, server); err != nil {
		log.Fatal(err)
	}
	if *show != "" {
		mux := http.NewServeMux()
		folder := at.EscapedPath() // a space would end the pattern
		mux.Handle(folder+"/", http.StripPrefix(at.Path, files))
		if folder != "" {
			mux.Handle("/{$}", http.RedirectHandler(folder+"/", http.StatusFound))
		}
		fmt.Printf("The site is at http://%s%s/\n", *show, folder)
		log.Fatal((&http.Server{Addr: *show, Handler: mux, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
	}
	if old, _ := os.ReadDir(*out); len(old) > 0 {
		log.Fatalf("%s already holds files. Name a new folder, or empty it yourself.", *out)
	}
	total := 0
	for name, b := range files {
		to := filepath.Join(*out, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(to, b, 0o644); err != nil {
			log.Fatal(err)
		}
		total += len(b)
	}
	fmt.Printf("%d files, %d KB, in %s. Nothing was uploaded.\n", len(files), total>>10, *out)
}
