// Package usage counts how Harmattan is used, on this computer only. It never sends anything.
// It holds rule codes, answers, rough timings and versions: nothing from a record, a file name or a place.
package usage

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Counts is everything that is kept, exactly as it is on disk.
type Counts struct {
	SchemaVersion int                       `json:"schemaVersion"`
	Off           bool                      `json:"off"`
	Since         string                    `json:"since,omitempty"` // the day counting began
	Runs          map[string]int            `json:"runs"`            // by command
	Records       map[string]int            `json:"records"`         // by answer
	Rules         map[string]map[string]int `json:"rules"`           // by rule, then answer
	Time          map[string]int            `json:"time"`            // by rough length
	Versions      map[string]int            `json:"versions"`        // of Harmattan
}

// Store is where the counts live. The zero Store keeps nothing.
type Store struct{ path string }

const most = 1 << 20

// Open finds the counts for this person. It gives a store that keeps nothing when there is no home
// folder, as in our container, or when HARMATTAN_COUNTS is off.
func Open() Store {
	if os.Getenv("HARMATTAN_COUNTS") == "off" {
		return Store{}
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return Store{}
	}
	return At(filepath.Join(dir, "harmattan", "counts.json"))
}

// At uses one file.
func At(path string) Store { return Store{path} }

// Path is where the counts are, or "" when nothing is kept.
func (s Store) Path() string { return s.path }

func empty() Counts {
	return Counts{SchemaVersion: 1, Runs: map[string]int{}, Records: map[string]int{}, Rules: map[string]map[string]int{}, Time: map[string]int{}, Versions: map[string]int{}}
}

// Read gives the counts, which are empty when there are none.
func (s Store) Read() (Counts, error) {
	c := empty()
	if s.path == "" {
		return c, nil
	}
	f, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, errors.New("cannot open the usage counts")
	}
	defer f.Close()
	got := empty()
	if json.NewDecoder(io.LimitReader(f, most)).Decode(&got) != nil || got.SchemaVersion != 1 {
		return c, errors.New("the usage counts are damaged; harmattan improve clear starts them again")
	}
	for _, m := range []*map[string]int{&got.Runs, &got.Records, &got.Time, &got.Versions} {
		if *m == nil {
			*m = map[string]int{}
		}
	}
	if got.Rules == nil {
		got.Rules = map[string]map[string]int{}
	}
	return got, nil
}

// Add counts one run. Only rules that ship with Harmattan are named, because a pack's codes could
// point to a programme or a state. first is true when this is the first thing ever kept.
func (s Store) Add(command, version string, p *rules.Pack, results []rules.Result, took time.Duration, day time.Time) (first bool) {
	if s.path == "" {
		return false
	}
	err := s.change(func(c *Counts) bool {
		if c.Off {
			return false
		}
		if first = c.Since == ""; first {
			c.Since = day.Format(time.DateOnly)
		}
		c.Runs[command]++
		c.Versions[version]++
		length := "under 1 second"
		if took >= 10*time.Second {
			length = "10 seconds or more"
		} else if took >= time.Second {
			length = "1 to 10 seconds"
		}
		c.Time[length]++
		for _, r := range results {
			c.Records[string(r.Answer)]++
			for _, f := range r.Findings {
				code := f.Code
				if _, ours := p.Owner[code]; f.From != "" || !ours && !standard(code) {
					code = "other packs"
				}
				if c.Rules[code] == nil {
					c.Rules[code] = map[string]int{}
				}
				c.Rules[code][string(f.Answer)]++
			}
		}
		return true
	})
	return first && err == nil // counting never gets in the way of a check
}

func standard(code string) bool { return len(code) == 8 && code[:5] == "FHIR-" }

// Clear removes every count and keeps the choice to be off.
func (s Store) Clear() error {
	return s.replace(func(old Counts) Counts { c := empty(); c.Off = old.Off; return c })
}

// Switch turns counting on or off. Turning it off also removes what was kept.
func (s Store) Switch(off bool) error {
	return s.replace(func(old Counts) Counts {
		if off {
			old = empty()
		}
		old.Off = off
		return old
	})
}

func (s Store) replace(f func(Counts) Counts) error {
	if s.path == "" {
		return errors.New("no usage counts are kept here")
	}
	return s.locked(func() error {
		old, _ := s.Read() // damaged counts are started again
		return s.write(f(old))
	})
}

func (s Store) change(f func(*Counts) bool) error {
	return s.locked(func() error {
		c, err := s.Read()
		if err != nil {
			return err
		}
		if !f(&c) {
			return nil
		}
		return s.write(c)
	})
}

var errBusy = errors.New("the usage counts are in use; try again")

// locked keeps two runs from losing each other's counts. A lock left by a crash is ignored after ten seconds.
func (s Store) locked(f func() error) error {
	if os.MkdirAll(filepath.Dir(s.path), 0o700) != nil {
		return errors.New("cannot make a folder for the usage counts")
	}
	lock := s.path + ".lock"
	for try := 0; ; try++ {
		err := os.Mkdir(lock, 0o700)
		if err == nil {
			break
		}
		if info, e := os.Stat(lock); e == nil && time.Since(info.ModTime()) > 10*time.Second {
			_ = os.Remove(lock)
			continue
		}
		if !errors.Is(err, os.ErrExist) {
			return errors.New("cannot write the usage counts")
		}
		if try == 50 {
			return errBusy
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer os.Remove(lock)
	return f()
}

func (s Store) write(c Counts) error {
	bad := errors.New("cannot write the usage counts")
	f, err := os.CreateTemp(filepath.Dir(s.path), "counts-*") // only this person can read it
	if err != nil {
		return bad
	}
	defer os.Remove(f.Name())
	e := json.NewEncoder(f)
	e.SetIndent("", " ")
	if errors.Join(e.Encode(c), f.Close()) != nil || os.Rename(f.Name(), s.path) != nil {
		return bad
	}
	return nil
}

// Total adds up one group.
func Total(m map[string]int) (n int) {
	for v := range maps.Values(m) {
		n += v
	}
	return n
}
