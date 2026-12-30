package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/issues"
	"github.com/harmattan-fhir/harmattan/internal/live"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/internal/shared"
	"github.com/harmattan-fhir/harmattan/internal/usage"
)

// What a finding can be.
const (
	good = "ok"
	warn = "look"
	bad  = "fix"
	skip = "skipped"
)

// finding is one thing doctor looked at. mend is set only where a safe repair exists.
type finding struct {
	About string `json:"about"`
	State string `json:"state"` // ok, look, fix or skipped
	Say   string `json:"say"`
	Fix   string `json:"fix,omitempty"`
	mend  func() error
}

// place is the machine doctor looks at, so tests can hand it a broken one.
type place struct {
	exe, path, home, shell, system, data string
	now                                  time.Time
	port                                 int
	get                                  func(string) string
	docker                               bool
}

func doctor(args []string, out, errs io.Writer, s report.Style) int {
	fs := flags("doctor")
	fix, asJSON := fs.Bool("fix", false, ""), fs.Bool("json", false, "")
	data, port := fs.String("data", "", ""), fs.Int("port", 4880, "")
	if rest, err := parse(fs, args); err != nil {
		return stop(errs, err)
	} else if len(rest) > 0 || *port < 0 || *port > 65535 {
		return stop(errs, errors.New("use harmattan doctor, with --fix to put things right"))
	}
	exe, err := os.Executable()
	if err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
	}
	home, _ := os.UserHomeDir()
	p := place{exe: exe, path: os.Getenv("PATH"), home: home, shell: os.Getenv("SHELL"), system: runtime.GOOS, data: *data, now: time.Now(), port: *port, get: os.Getenv, docker: true}
	if style(errs) {
		fmt.Fprint(errs, "Looking at this install...")
	}
	found := p.examine()
	if style(errs) {
		fmt.Fprint(errs, "\r\x1b[K")
	}
	var mended []string
	if *fix {
		mended = p.repair(found)
		found = p.examine()
	}
	broken := slices.ContainsFunc(found, func(f finding) bool { return f.State == bad })
	if *asJSON {
		e := json.NewEncoder(out)
		e.SetIndent("", "  ")
		if e.Encode(map[string]any{"schemaVersion": 1, "version": version, "system": runtime.GOOS + "/" + runtime.GOARCH, "healthy": !broken, "fixed": mended, "findings": found}) != nil {
			return unable
		}
	} else {
		say(out, s, found, mended)
	}
	if broken {
		return problems
	}
	return passed
}

func say(out io.Writer, s report.Style, found []finding, mended []string) {
	fmt.Fprintf(out, "%s %s on %s/%s\n\n", s.Brand("Harmattan"), version, runtime.GOOS, runtime.GOARCH)
	wide, broken, look, mendable := 0, 0, 0, false
	for _, f := range found {
		wide = max(wide, len(f.About))
	}
	for _, f := range found {
		word := s.Good(s.Sign("✓", "ok  "))
		switch f.State {
		case bad:
			word = s.Bad(s.Sign("✗", "fix "))
			broken++
			mendable = mendable || f.mend != nil
		case warn:
			word = s.Warn(s.Sign("!", "look"))
			look++
		case skip:
			word = s.Soft(s.Sign("-", "skip"))
		}
		edge := 2 + len(s.Sign("x", "skip")) + 2 + wide + 2
		fmt.Fprintf(out, "  %s  %s  %s\n", word, s.Bold(fmt.Sprintf("%-*s", wide, f.About)), s.Wrap(f.Say, edge))
		if f.Fix != "" {
			fmt.Fprintf(out, "%s%s\n", strings.Repeat(" ", edge), s.Name(f.Fix))
		}
	}
	fmt.Fprintln(out)
	for _, m := range mended {
		fmt.Fprintf(out, "%s %s\n", s.Good("Fixed:"), m)
	}
	switch {
	case broken > 0 && mendable:
		fmt.Fprintf(out, "%s Run %s\n", s.Bold(report.Plural(broken, "thing")+" to fix."), s.Name("harmattan doctor --fix"))
	case broken > 0:
		fmt.Fprintf(out, "%s Follow the line under each one.\nStill stuck? Report it: %s\n", s.Bold(report.Plural(broken, "thing")+" to fix."), issues.Bug(issues.Project))
	case look > 0:
		fmt.Fprintf(out, "%s %s to look at.\n", s.Bold("Harmattan works."), report.Plural(look, "thing"))
	default:
		fmt.Fprintf(out, "%s Next: %s\n", s.Bold("Harmattan is ready."), s.Name("harmattan try"))
	}
}

// examine looks at everything and changes nothing.
func (p place) examine() []finding {
	out := []finding{p.rules(), p.clock(), p.age(), p.command(), p.counts(), p.free()}
	if p.data != "" {
		out = append(out, p.team())
	}
	for _, name := range []string{"HARMATTAN_KEY", "HARMATTAN_AUTH"} {
		if p.get(name) != "" || p.get(name+"_FILE") != "" {
			out = append(out, p.secret(name))
		}
	}
	if p.docker && !p.contained() {
		out = append(out, engineOf())
	}
	return out
}

// repair does every safe repair and says what it did.
func (p place) repair(found []finding) (done []string) {
	for _, f := range found {
		if f.mend == nil {
			continue
		}
		if err := f.mend(); err == nil {
			done = append(done, f.About)
		}
	}
	return done
}

// tidy hides the home folder, whose name is often a person's.
func (p place) tidy(path string) string {
	if p.home != "" {
		if rest, ok := strings.CutPrefix(path, p.home+string(os.PathSeparator)); ok {
			return "~" + string(os.PathSeparator) + rest
		}
	}
	return intake.Clean(path)
}

// contained is true in our image, where the program sits at the root and there is nothing else.
func (p place) contained() bool { return p.system == "linux" && filepath.Dir(p.exe) == "/" }

// rules proves that the checker still tells a good record from a bad one.
func (p place) rules() finding {
	f := finding{About: "Rules", State: bad, Fix: "Install Harmattan again: this copy is damaged"}
	e, err := loadOnce()
	if err != nil {
		f.Say = "The rules or the health standard could not be opened."
		return f
	}
	for _, want := range []rules.Answer{rules.Accept, rules.Reject} {
		all := patients.Situations()
		i := slices.IndexFunc(all, func(s patients.Situation) bool { return s.Expect == string(want) })
		var b intake.Batch
		raw, err := json.Marshal(all[i].Document())
		if err == nil {
			err = b.Add(all[i].Code, raw)
		}
		if err != nil {
			f.Say = "A built-in case could not be read."
			return f
		}
		r := report.New(version, e.Pack, "", e.Check(context.Background(), b, patients.AsOf))
		if (r.Totals.Reject > 0) != (want == rules.Reject) || r.Totals.NotChecked > 0 {
			f.Say = "A built-in case got the wrong answer."
			return f
		}
	}
	return finding{About: "Rules", State: good, Say: fmt.Sprintf("%d rules loaded, and the built-in cases get the right answers.", len(e.Pack.Rules))}
}

// clock compares today with the newest rule, which was written before this program was built.
func (p place) clock() finding {
	newest := newestRule()
	today := p.now.Format(time.DateOnly)
	if today < newest {
		return finding{About: "Clock", State: bad, Say: "This machine says today is " + today + ", which is before Harmattan was made. Good records will be refused, because their dates look like the future.", Fix: "Set the date and time, and turn on automatic time"}
	}
	return finding{About: "Clock", State: good, Say: "Today is " + today + "."}
}

// newestRule is the date of the newest built-in rule, which was written before this program was built.
func newestRule() string {
	newest := ""
	if e, err := loadOnce(); err == nil {
		for _, r := range e.Pack.Rules {
			newest = max(newest, r.Date)
		}
	}
	return newest
}

// age says when the rules are getting old. Harmattan never looks for updates by itself.
func (p place) age() finding {
	const about = "Updates"
	made, err := time.Parse(time.DateOnly, newestRule())
	if err != nil {
		return finding{About: about, State: skip, Say: "The rules could not be read."}
	}
	if months := int(p.now.Sub(made).Hours() / 24 / 30); months >= 6 {
		return finding{About: about, State: warn, Say: fmt.Sprintf("The newest rule here is %d months old. National guides change, so look for a newer release.", months), Fix: "harmattan update --check"}
	}
	return finding{About: about, State: good, Say: "The newest rule is from " + made.Format("2 January 2006") + "."}
}

// command checks that typing "harmattan" runs this copy.
func (p place) command() finding {
	const about = "Command"
	dir := filepath.Dir(p.exe)
	if p.contained() {
		return finding{About: about, State: skip, Say: "This is the container image."}
	}
	for _, d := range filepath.SplitList(p.path) {
		at := filepath.Join(d, filepath.Base(p.exe))
		if real, err := filepath.EvalSymlinks(at); err == nil {
			at = real
		} else {
			continue
		}
		if at != p.real() {
			return finding{About: about, State: warn, Say: "Typing harmattan runs another copy, at " + p.tidy(at) + ". This one is at " + p.tidy(p.exe) + ".", Fix: "Remove the copy you do not want"}
		}
		return finding{About: about, State: good, Say: "Installed at " + p.tidy(p.exe) + "."}
	}
	if strings.HasPrefix(dir, filepath.Clean(os.TempDir())) && p.home == "" || filepath.Base(dir) == "bin" && fileThere(filepath.Join(filepath.Dir(dir), "go.mod")) {
		return finding{About: about, State: skip, Say: "Running from a source folder, not an install."}
	}
	f := finding{About: about, State: bad, Say: "Your terminal cannot find harmattan, because " + p.tidy(dir) + " is not on its PATH.", Fix: "harmattan doctor --fix"}
	file, line := p.profile(dir)
	if file == "" {
		f.Fix = "Add that folder to PATH in your system settings"
		return f
	}
	if raw, err := os.ReadFile(file); err == nil && strings.Contains(string(raw), line) {
		return finding{About: about, State: warn, Say: p.tidy(file) + " already adds it.", Fix: "Open a new terminal"}
	}
	f.mend = func() error { return appendLine(file, line) }
	return f
}

func (p place) real() string {
	if r, err := filepath.EvalSymlinks(p.exe); err == nil {
		return r
	}
	return p.exe
}

func fileThere(path string) bool { _, err := os.Stat(path); return err == nil }

// profile names the file a new terminal reads, and the line that adds a folder to it.
func (p place) profile(dir string) (file, line string) {
	if p.home == "" || p.system == "windows" || strings.ContainsAny(dir, "'\"$`\\\n") {
		return "", ""
	}
	line = `export PATH="` + dir + `:$PATH" # Harmattan`
	switch filepath.Base(p.shell) {
	case "zsh":
		return filepath.Join(p.home, ".zshrc"), line
	case "bash":
		if p.system == "darwin" {
			return filepath.Join(p.home, ".bash_profile"), line
		}
		return filepath.Join(p.home, ".bashrc"), line
	case "fish":
		return filepath.Join(p.home, ".config", "fish", "conf.d", "harmattan.fish"), `fish_add_path "` + dir + `" # Harmattan`
	}
	return filepath.Join(p.home, ".profile"), line
}

// appendLine adds one line and leaves the rest of the file as it was.
func appendLine(file, line string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	raw, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		line = "\n" + line
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line + "\n")
	return errors.Join(err, f.Close())
}

func (p place) counts() finding {
	const about = "Usage counts"
	s := usage.Open()
	if s.Path() == "" {
		return finding{About: about, State: good, Say: "None are kept here."}
	}
	c, err := s.Read()
	switch {
	case err != nil:
		return finding{About: about, State: warn, Say: "The counts cannot be read. Checks still work.", Fix: "harmattan improve clear"}
	case c.Off:
		return finding{About: about, State: good, Say: "Turned off."}
	}
	return finding{About: about, State: good, Say: "Kept on this machine only."}
}

// free looks at the port the checker opens on.
func (p place) free() finding {
	const about = "Port"
	at := fmt.Sprintf("127.0.0.1:%d", p.port)
	l, err := net.Listen("tcp", at)
	if err == nil {
		_ = l.Close()
		return finding{About: about, State: good, Say: fmt.Sprintf("%d is free for harmattan serve.", p.port)}
	}
	c := http.Client{Timeout: 2 * time.Second}
	if res, err := c.Get("http://" + at + "/health"); err == nil {
		_ = res.Body.Close()
		if res.Header.Get("Harmattan-Health") != "" {
			return finding{About: about, State: good, Say: fmt.Sprintf("Harmattan is already open at http://localhost:%d.", p.port)}
		}
	}
	next := p.port + 1
	for ; next < min(p.port+50, 65535); next++ {
		if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", next)); err == nil {
			_ = l.Close()
			break
		}
	}
	return finding{About: about, State: warn, Say: fmt.Sprintf("Another program is using %d.", p.port), Fix: fmt.Sprintf("harmattan serve --port %d", next)}
}

// team looks at a shared folder, which holds names and password hashes.
func (p place) team() finding {
	const about = "Team folder"
	info, err := os.Stat(p.data)
	where := p.tidy(p.data)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return finding{About: about, State: bad, Say: where + " is not there.", Fix: "harmattan doctor --fix --data " + where, mend: func() error { return os.MkdirAll(p.data, 0o700) }}
	case err != nil || !info.IsDir():
		return finding{About: about, State: bad, Say: where + " is not a folder this user can open.", Fix: "Run Harmattan as the user who owns it"}
	case p.system != "windows" && info.Mode().Perm()&0o077 != 0:
		return finding{About: about, State: bad, Say: "Other people on this machine can look in " + where + ", which holds password hashes.", Fix: "harmattan doctor --fix --data " + where, mend: func() error { return os.Chmod(p.data, 0o700) }}
	}
	d, err := shared.Open(p.data)
	if err != nil {
		return finding{About: about, State: bad, Say: strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + ".", Fix: "harmattan restore backup.tar.gz --data <a new folder>"}
	}
	f, err := os.CreateTemp(p.data, ".doctor-*")
	if err != nil {
		return finding{About: about, State: bad, Say: "This user cannot write in " + where + ".", Fix: "Run Harmattan as the user who owns it"}
	}
	_, _ = f.Close(), os.Remove(f.Name())
	list, _ := d.Users()
	if len(list) == 0 {
		return finding{About: about, State: warn, Say: "Nobody can sign in yet.", Fix: "harmattan users add amina --role manager --data " + where}
	}
	return finding{About: about, State: good, Say: fmt.Sprintf("People who can sign in: %d.", len(list))}
}

// secret says whether a secret can be used, and never what it is.
func (p place) secret(name string) finding {
	f := finding{About: name, State: bad}
	v := p.get(name)
	if path := p.get(name + "_FILE"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			f.Say, f.Fix = "The file named in "+name+"_FILE cannot be read.", "Check that it is there and that this user may read it"
			return f
		}
		v = strings.TrimSpace(string(raw))
	}
	if name == "HARMATTAN_KEY" && len(v) < live.MinKey {
		f.Say, f.Fix = fmt.Sprintf("The key is shorter than %d characters.", live.MinKey), "openssl rand -hex 32"
		return f
	}
	return finding{About: name, State: good, Say: "Set."}
}

// engineOf looks for Docker, which is one way to run Harmattan and never needed by this copy.
func engineOf() finding {
	const about = "Docker"
	if _, err := exec.LookPath("docker"); err != nil {
		return finding{About: about, State: skip, Say: "Not installed. This copy does not need it."}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, "docker", "info", "--format", "{{.ServerVersion}}").Run() != nil {
		return finding{About: about, State: skip, Say: "Installed but not running. This copy does not need it."}
	}
	return finding{About: about, State: good, Say: "Running, so the container image works here too."}
}
