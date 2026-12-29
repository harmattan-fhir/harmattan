// Package shared lets a team use one Harmattan: who may do what, and what was done.
// It keeps names, password hashes, rule codes and totals. It never keeps anything from a record.
package shared

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Roles, from the least to the most trusted.
const (
	Checker = "checker" // checks records and reads rules
	Manager = "manager" // also sees history and counts
)

const (
	usersFile   = "users.json"
	historyFile = "history.jsonl"
	// CountsFile is where a shared install keeps its usage counts.
	CountsFile = "counts.json"
	mostUsers  = 1000
	mostLine   = 64 << 10
)

var nameForm = regexp.MustCompile(`^[a-z][a-z0-9.-]{0,39}$`)

// User is one person. The password itself is never kept.
type User struct {
	Name  string `json:"name"`
	Role  string `json:"role"`
	Hash  string `json:"hash"`
	Added string `json:"added"`
}

// Event is one line of history.
type Event struct {
	At      string         `json:"at"`
	Who     string         `json:"who"`
	Did     string         `json:"did"`
	To      string         `json:"to,omitempty"` // the user a change was about
	Role    string         `json:"role,omitempty"`
	RulesID string         `json:"rulesId,omitempty"`
	Records map[string]int `json:"records,omitempty"` // by answer
	Rules   map[string]int `json:"rules,omitempty"`   // by code
}

// Desk is one shared folder.
type Desk struct {
	dir string
	mu  sync.Mutex
}

// Open uses a folder that is already there.
func Open(dir string) (*Desk, error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, errors.New("the --data folder is not there; make it first")
	}
	d := &Desk{dir: dir}
	_, err = d.Users()
	return d, err
}

// Path names a file in the folder.
func (d *Desk) Path(name string) string { return filepath.Join(d.dir, name) }

// Users lists everyone.
func (d *Desk) Users() ([]User, error) {
	raw, err := os.ReadFile(d.Path(usersFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("the list of users cannot be read")
	}
	return readUsers(raw)
}

func readUsers(raw []byte) ([]User, error) {
	var out []User
	if json.Unmarshal(raw, &out) != nil || len(out) > mostUsers {
		return nil, errors.New("the list of users is damaged")
	}
	seen := map[string]bool{}
	for _, u := range out {
		sum, err := hex.DecodeString(u.Hash)
		if !nameForm.MatchString(u.Name) || seen[u.Name] || !role(u.Role) || err != nil || len(sum) != sha256.Size {
			return nil, errors.New("the list of users is damaged")
		}
		seen[u.Name] = true
	}
	return out, nil
}

func role(s string) bool { return s == Checker || s == Manager }

// change edits the list of users while no other Harmattan does, and writes it down.
func (d *Desk) change(e Event, f func([]User) ([]User, error)) error {
	lock := d.Path(usersFile + ".lock")
	l, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("someone else is changing the users; if nobody is, remove %s", usersFile+".lock")
	}
	if err != nil {
		return errors.New("the --data folder cannot be written to")
	}
	_ = l.Close()
	defer os.Remove(lock)
	list, err := d.Users()
	if err != nil {
		return err
	}
	if list, err = f(list); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(list, "", " ")
	if err != nil {
		return err
	}
	// History first: a change nobody can trace is worse than a line about one that failed.
	if err := d.Write(e); err != nil {
		return err
	}
	return replace(d.Path(usersFile), raw)
}

// replace swaps a file in one step, so a power cut leaves the old one or the new one.
func replace(path string, raw []byte) error {
	bad := errors.New("the --data folder cannot be written to")
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*") // made readable by its owner only
	if err != nil {
		return bad
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return bad
	}
	return nil
}

const byHand = "someone at the server"

// Add makes a user and gives the password, which is shown once and never kept.
func (d *Desk) Add(name, r string, now time.Time) (string, error) {
	if !nameForm.MatchString(name) {
		return "", errors.New("use a name of small letters, digits, dots and dashes, such as amina.b")
	}
	if !role(r) {
		return "", errors.New("choose --role checker or --role manager")
	}
	pass := rand.Text()
	err := d.change(Event{At: stamp(now), Who: byHand, Did: "added a user", To: name, Role: r}, func(list []User) ([]User, error) {
		if slices.ContainsFunc(list, func(u User) bool { return u.Name == name }) {
			return nil, errors.New("there is already a user with that name")
		}
		if len(list) >= mostUsers {
			return nil, errors.New("there are too many users")
		}
		return append(list, User{name, r, hash(pass), stamp(now)}), nil
	})
	if err != nil {
		return "", err
	}
	return pass, nil
}

// First makes one manager, named "manager", on a folder that has nobody yet, so a hosted install can start by itself.
// The password must be as hard to guess as the ones we make, because only a fast hash of it is kept.
func (d *Desk) First(pass string, now time.Time) (made bool, err error) {
	if list, err := d.Users(); err != nil || len(list) > 0 {
		return false, err
	}
	if len(pass) < 32 {
		return false, errors.New("the first password needs at least 32 characters. Make one with: openssl rand -hex 32")
	}
	err = d.change(Event{At: stamp(now), Who: byHand, Did: "added a user", To: Manager, Role: Manager}, func(list []User) ([]User, error) {
		if len(list) > 0 {
			return list, nil // another copy got here first
		}
		return []User{{Manager, Manager, hash(pass), stamp(now)}}, nil
	})
	return err == nil, err
}

// SetRole changes what a user may do.
func (d *Desk) SetRole(name, r string, now time.Time) error {
	if !role(r) {
		return errors.New("choose --role checker or --role manager")
	}
	return d.change(Event{At: stamp(now), Who: byHand, Did: "changed a role", To: name, Role: r}, func(list []User) ([]User, error) {
		i := slices.IndexFunc(list, func(u User) bool { return u.Name == name })
		if i < 0 {
			return nil, errors.New("there is no user with that name")
		}
		list[i].Role = r
		return list, nil
	})
}

// Remove takes a user away. It works at once, even while the page runs.
func (d *Desk) Remove(name string, now time.Time) error {
	return d.change(Event{At: stamp(now), Who: byHand, Did: "removed a user", To: name}, func(list []User) ([]User, error) {
		n := len(list)
		if list = slices.DeleteFunc(list, func(u User) bool { return u.Name == name }); len(list) == n {
			return nil, errors.New("there is no user with that name")
		}
		return list, nil
	})
}

// hash is enough for our passwords because we make them: 128 random bits cannot be guessed from a hash.
func hash(pass string) string {
	sum := sha256.Sum256([]byte(pass))
	return hex.EncodeToString(sum[:])
}

// Who gives the role behind a name and password, or "".
func (d *Desk) Who(name, pass string) string {
	list, err := d.Users() // read each time, so a removed user is out at once
	if err != nil {
		return ""
	}
	got, found := []byte(hash(pass)), ""
	for _, u := range list {
		if subtle.ConstantTimeCompare(got, []byte(u.Hash)) == 1 && u.Name == name {
			found = u.Role
		}
	}
	return found
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Started notes that the page opened, and with which rules.
func (d *Desk) Started(rulesID string, now time.Time) error {
	return d.Write(Event{At: stamp(now), Who: byHand, Did: "started Harmattan", RulesID: rulesID})
}

// Checked notes a check by its totals and rule codes.
func (d *Desk) Checked(who, rulesID string, results []rules.Result, now time.Time) error {
	e := Event{At: stamp(now), Who: who, Did: "checked records", RulesID: rulesID, Records: map[string]int{}, Rules: map[string]int{}}
	for _, r := range results {
		e.Records[string(r.Answer)]++
		for _, f := range r.Findings {
			e.Rules[f.Code]++
		}
	}
	return d.Write(e)
}

// Did notes anything else a user did.
func (d *Desk) Did(who, what string, now time.Time) error {
	return d.Write(Event{At: stamp(now), Who: who, Did: what})
}

// Write adds one line of history.
func (d *Desk) Write(e Event) error {
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	f, err := os.OpenFile(d.Path(historyFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return errors.New("the history cannot be written")
	}
	_, err = f.Write(append(raw, '\n'))
	if errors.Join(err, f.Close()) != nil {
		return errors.New("the history cannot be written")
	}
	return nil
}

// History gives the last lines, newest first. broken counts lines that could not be read.
func (d *Desk) History(most int) (out []Event, broken int, err error) {
	f, err := os.Open(d.Path(historyFile))
	if errors.Is(err, os.ErrNotExist) {
		return []Event{}, 0, nil
	}
	if err != nil {
		return nil, 0, errors.New("the history cannot be read")
	}
	defer f.Close()
	out, broken, err = readHistory(f, most)
	slices.Reverse(out)
	return out, broken, err
}

func readHistory(r io.Reader, most int) (out []Event, broken int, err error) {
	s := bufio.NewScanner(r)
	s.Buffer(nil, mostLine)
	out = []Event{}
	for s.Scan() {
		if len(bytes.TrimSpace(s.Bytes())) == 0 {
			continue
		}
		var e Event
		if json.Unmarshal(s.Bytes(), &e) != nil || e.At == "" || e.Did == "" {
			broken++ // such as a line a power cut left half written
			continue
		}
		if out = append(out, e); len(out) >= 2*most {
			out = slices.Delete(out, 0, len(out)-most)
		}
	}
	if s.Err() != nil {
		return nil, broken, errors.New("the history cannot be read")
	}
	return out[max(0, len(out)-most):], broken, nil
}
