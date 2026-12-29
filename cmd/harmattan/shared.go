package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/shared"
)

// users says who may use a shared page. It runs on the server only; the page cannot change people.
func users(args []string, out, errs io.Writer) int {
	fs := flags("users")
	data, role := fs.String("data", "", ""), fs.String("role", "", "")
	at, err := parse(fs, args)
	if err != nil {
		return stop(errs, err)
	}
	if *data == "" {
		return stop(errs, errors.New("say which folder: harmattan users --data /data"))
	}
	d, err := shared.Open(*data)
	if err != nil {
		return stop(errs, err)
	}
	now := time.Now()
	switch {
	case len(at) == 0:
		list, err := d.Users()
		if err != nil {
			return stop(errs, err)
		}
		for _, u := range list {
			fmt.Fprintf(out, "%-8s %s\n", u.Role, u.Name)
		}
		if len(list) == 0 {
			fmt.Fprintln(out, "Nobody yet.")
		}
	case at[0] == "add" && len(at) == 2:
		pass, err := d.Add(at[1], *role, now)
		if err != nil {
			return stop(errs, err)
		}
		fmt.Fprintf(errs, "Password for %s. It is shown once; pass it on safely:\n", at[1])
		fmt.Fprintln(out, pass)
	case at[0] == "role" && len(at) == 2:
		err = d.SetRole(at[1], *role, now)
	case at[0] == "remove" && len(at) == 2:
		err = d.Remove(at[1], now)
	default:
		err = errors.New("use harmattan users add, role or remove, then one name")
	}
	if err != nil {
		return stop(errs, err)
	}
	return passed
}

// history shows what was done on a shared page, newest first.
func history(args []string, out, errs io.Writer) int {
	fs := flags("history")
	data, n := fs.String("data", "", ""), fs.Int("n", 50, "")
	if at, err := parse(fs, args); err != nil {
		return stop(errs, err)
	} else if len(at) > 0 || *data == "" || *n < 1 || *n > 100_000 {
		return stop(errs, errors.New("use harmattan history --data /data --n 50"))
	}
	d, err := shared.Open(*data)
	if err != nil {
		return stop(errs, err)
	}
	list, broken, err := d.History(*n)
	if err != nil {
		return stop(errs, err)
	}
	for _, e := range list {
		line := []string{e.At, e.Who, e.Did}
		for _, x := range []string{e.To, e.Role} {
			if x != "" {
				line = append(line, x)
			}
		}
		for _, k := range slices.Sorted(maps.Keys(e.Records)) {
			line = append(line, fmt.Sprintf("%s %d", k, e.Records[k]))
		}
		line = append(line, slices.Sorted(maps.Keys(e.Rules))...)
		fmt.Fprintln(out, intake.Clean(strings.Join(line, "  ")))
	}
	if broken > 0 {
		fmt.Fprintf(errs, "Damaged lines left out: %d.\n", broken)
	}
	return passed
}

// backup saves a shared folder to one file; restore fills a new folder from it.
func backup(cmd string, args []string, errs io.Writer) int {
	fs := flags(cmd)
	data := fs.String("data", "", "")
	at, err := parse(fs, args)
	if err != nil {
		return stop(errs, err)
	}
	if len(at) != 1 || *data == "" {
		return stop(errs, fmt.Errorf("use harmattan %s backup.tar.gz --data /data", cmd))
	}
	if cmd == "restore" {
		f, err := os.Open(at[0])
		if err != nil {
			return stop(errs, fmt.Errorf("cannot open %s", intake.Clean(at[0])))
		}
		defer f.Close()
		if err := shared.Restore(f, *data); err != nil {
			return stop(errs, err)
		}
		fmt.Fprintf(errs, "Restored into %s\n", intake.Clean(*data))
		return passed
	}
	d, err := shared.Open(*data)
	if err != nil {
		return stop(errs, err)
	}
	f, err := create(at[0])
	if err != nil {
		return stop(errs, err)
	}
	if err := errors.Join(d.Backup(f, time.Now()), f.Sync(), f.Close()); err != nil {
		_ = os.Remove(at[0]) // half a backup is worse than none, and create made this file just now
		return stop(errs, err)
	}
	fmt.Fprintf(errs, "Backup saved to %s. It holds names and password hashes, so keep it private.\n", intake.Clean(at[0]))
	return passed
}
