package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/web"
)

func patient(t *testing.T) (place, string) {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(bin, "harmattan")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	made, err := time.Parse(time.DateOnly, newestRule()) // not today, or these tests would fail when the rules get old
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return place{exe: exe, path: bin, home: home, shell: "/bin/zsh", system: "linux", now: made.AddDate(0, 0, 1), port: port, get: func(string) string { return "" }}, bin
}

func state(list []finding, about string) (string, string) {
	for _, f := range list {
		if f.About == about {
			return f.State, f.Say + " " + f.Fix
		}
	}
	return "", ""
}

func TestDoctorPassesAGoodInstall(t *testing.T) {
	p, _ := patient(t)
	for _, f := range p.examine() {
		if f.State == bad || f.State == warn {
			t.Errorf("%+v", f)
		}
	}
	code, out, errs := call("doctor", "--json", "--port", "0")
	var got struct{ Findings []finding }
	if json.Unmarshal([]byte(out), &got) != nil || len(got.Findings) < 4 || code == unable {
		t.Error(code, out, errs)
	}
}

func TestDoctorFixesThePath(t *testing.T) {
	p, bin := patient(t)
	p.path = "/usr/bin"
	if s, say := state(p.examine(), "Command"); s != bad || !strings.Contains(say, "doctor --fix") {
		t.Error(s, say)
	}
	profile := filepath.Join(p.home, ".zshrc")
	if err := os.WriteFile(profile, []byte("alias a=b"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		p.repair(p.examine())
	}
	raw, _ := os.ReadFile(profile)
	if got := string(raw); !strings.HasPrefix(got, "alias a=b\n") || strings.Count(got, bin) != 1 {
		t.Errorf("%q", got)
	}
}

func TestDoctorFindsAnotherCopy(t *testing.T) {
	p, bin := patient(t)
	old := t.TempDir()
	if err := os.WriteFile(filepath.Join(old, "harmattan"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.path = old + string(os.PathListSeparator) + bin
	if s, say := state(p.examine(), "Command"); s != warn || !strings.Contains(say, "another copy") {
		t.Error(s, say)
	}
}

// A machine whose clock went back refuses good records, because their dates look like the future.
func TestDoctorFindsAWrongClock(t *testing.T) {
	p, _ := patient(t)
	p.now = time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)
	if s, say := state(p.examine(), "Clock"); s != bad || !strings.Contains(say, "2019-01-01") {
		t.Error(s, say)
	}
}

func TestDoctorLooksAtThePort(t *testing.T) {
	p, _ := patient(t)
	busy := httptest.NewServer(http.NotFoundHandler())
	defer busy.Close()
	p.port = busy.Listener.Addr().(*net.TCPAddr).Port
	if s, say := state(p.examine(), "Port"); s != warn || !strings.Contains(say, "harmattan serve --port") {
		t.Error(s, say)
	}
	ours := httptest.NewServer(web.Handler(web.Config{Hosts: []string{"x"}}))
	defer ours.Close()
	p.port = ours.Listener.Addr().(*net.TCPAddr).Port
	if s, say := state(p.examine(), "Port"); s != good || !strings.Contains(say, "already") {
		t.Error(s, say)
	}
}

func TestDoctorLooksAtATeamFolder(t *testing.T) {
	p, _ := patient(t)
	p.data = filepath.Join(p.home, "team")
	if s, say := state(p.examine(), "Team folder"); s != bad || !strings.Contains(say, "--fix") {
		t.Error(s, say)
	}
	p.repair(p.examine())
	if info, err := os.Stat(p.data); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatal(info, err)
	}
	if s, say := state(p.examine(), "Team folder"); s != warn || !strings.Contains(say, "users add") {
		t.Error(s, say)
	}
	if code, _, errs := call("users", "add", "amina", "--role", "manager", "--data", p.data); code != passed {
		t.Fatal(errs)
	}
	if err := os.Chmod(p.data, 0o755); err != nil {
		t.Fatal(err)
	}
	if s, _ := state(p.examine(), "Team folder"); s != bad {
		t.Error("everyone on the machine can look in, and doctor said nothing")
	}
	p.repair(p.examine())
	if s, say := state(p.examine(), "Team folder"); s != good {
		t.Error(s, say)
	}
}

func TestDoctorLooksAtSecrets(t *testing.T) {
	p, _ := patient(t)
	p.get = func(n string) string { return map[string]string{"HARMATTAN_KEY": "ZZshort"}[n] }
	if s, say := state(p.examine(), "HARMATTAN_KEY"); s != bad || strings.Contains(say, "ZZ") {
		t.Error(s, say)
	}
	p.get = func(n string) string {
		return map[string]string{"HARMATTAN_AUTH_FILE": filepath.Join(p.home, "none")}[n]
	}
	if s, say := state(p.examine(), "HARMATTAN_AUTH"); s != bad || strings.Contains(say, p.home) {
		t.Error(s, say)
	}
}

func TestFirstManager(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(firstPassword, "short")
	if code, _, errs := call("serve", "--shared", dir, "--listen", "127.0.0.1:999999"); code != unable || !strings.Contains(errs, "32 characters") {
		t.Error(code, errs)
	}
	pass := strings.Repeat("ZZa1", 10)
	t.Setenv(firstPassword, pass)
	for range 2 {
		if _, _, errs := call("serve", "--shared", dir, "--listen", "127.0.0.1:999999"); strings.Contains(errs, "ZZ") || !strings.Contains(errs, "cannot listen") {
			t.Error(errs)
		}
	}
	if _, out, _ := call("users", "--data", dir); out != "manager  manager\n" {
		t.Errorf("%q", out)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "users.json"))
	if strings.Contains(string(raw), "ZZ") {
		t.Error("the password was kept")
	}
}

// Nothing looks for updates by itself, so an old copy has to say so when a person asks how it is.
func TestDoctorNoticesOldRules(t *testing.T) {
	p, _ := patient(t)
	if s, _ := state(p.examine(), "Updates"); s != good {
		t.Error("a new copy is called old")
	}
	p.now = p.now.AddDate(1, 0, 0)
	if s, say := state(p.examine(), "Updates"); s != warn || !strings.Contains(say, "months") {
		t.Error(s, say)
	}
}
