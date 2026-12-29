package shared

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

var day = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func open(t *testing.T) *Desk {
	t.Helper()
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestUsers(t *testing.T) {
	d := open(t)
	pass, err := d.Add("amina", Manager, day)
	if err != nil || len(pass) < 26 {
		t.Fatal(pass, err)
	}
	other, _ := d.Add("musa.b", Checker, day)
	for _, c := range [][3]string{{"amina", pass, Manager}, {"musa.b", other, Checker}, {"amina", other, ""}, {"amina", "", ""}, {"", pass, ""}, {"", "", ""}, {"nobody", pass, ""}} {
		if got := d.Who(c[0], c[1]); got != c[2] {
			t.Errorf("%s: %q, want %q", c[0], got, c[2])
		}
	}
	for _, c := range [][2]string{{"amina", Checker}, {"Amina", Checker}, {"../x", Checker}, {"", Checker}, {"ok", "king"}, {"ok", ""}} {
		if _, err := d.Add(c[0], c[1], day); err == nil {
			t.Error("added", c)
		}
	}
	if d.SetRole("nobody", Checker, day) == nil || d.SetRole("amina", "king", day) == nil || d.Remove("nobody", day) == nil {
		t.Error("changed somebody who is not there")
	}
	if err := d.SetRole("amina", Checker, day); err != nil || d.Who("amina", pass) != Checker {
		t.Error("the role did not change", err)
	}
	if err := d.Remove("amina", day); err != nil || d.Who("amina", pass) != "" {
		t.Error("a removed user can still sign in", err)
	}
	var all []byte
	for _, f := range []string{usersFile, historyFile} {
		raw, _ := os.ReadFile(d.Path(f))
		all = append(all, raw...)
		if info, err := os.Stat(d.Path(f)); err != nil || info.Mode().Perm() != 0o600 {
			t.Error(f, "can be read by others")
		}
	}
	if bytes.Contains(all, []byte(pass)) || bytes.Contains(all, []byte(other)) {
		t.Error("a password was kept")
	}
	list, broken, err := d.History(100)
	if err != nil || broken != 0 || len(list) != 4 || list[0].Did != "removed a user" || list[3].To != "amina" {
		t.Error(list, broken, err)
	}
}

func TestDamagedUsersLetNobodyIn(t *testing.T) {
	d := open(t)
	pass, _ := d.Add("amina", Manager, day)
	good, _ := os.ReadFile(d.Path(usersFile))
	for _, bad := range []string{"", "{", `[{"name":"amina","role":"manager","hash":""}]`, strings.Replace(string(good), "manager", "king", 1), "[" + strings.Trim(string(good), "[]\n ") + "," + strings.Trim(string(good), "[]\n ") + "]"} {
		if err := os.WriteFile(d.Path(usersFile), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if d.Who("amina", pass) != "" || d.Who("amina", "") != "" {
			t.Errorf("signed in from %q", bad)
		}
		if _, err := Open(d.dir); err == nil {
			t.Errorf("opened with %q", bad)
		}
	}
}

func TestHistory(t *testing.T) {
	d := open(t)
	res := []rules.Result{{Record: "ZZfile", Answer: rules.Flag, Findings: []rules.Finding{{Rule: rules.Rule{Code: "NG-ID-002"}, Where: "ZZ", Detail: "ZZ"}}}, {Answer: rules.Accept}}
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			if err := d.Checked("musa", "id1", res, day); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	raw, _ := os.ReadFile(d.Path(historyFile))
	if strings.Contains(string(raw), "ZZ") {
		t.Error("history repeats a record")
	}
	f, _ := os.OpenFile(d.Path(historyFile), os.O_APPEND|os.O_WRONLY, 0)
	_, _ = f.WriteString("{\"at\":\"half\n")
	_ = f.Close()
	_ = d.Did("musa", "cleared the counts", day)
	list, broken, err := d.History(5)
	if err != nil || broken != 1 || len(list) != 5 || list[0].Did != "cleared the counts" || list[1].Records["flag"] != 1 || list[1].Rules["NG-ID-002"] != 1 {
		t.Error(list, broken, err)
	}
}

func TestBackup(t *testing.T) {
	d := open(t)
	if d.Backup(&bytes.Buffer{}, day) == nil {
		t.Error("backed up nothing")
	}
	pass, _ := d.Add("amina", Manager, day)
	_ = os.WriteFile(d.Path(CountsFile), []byte(`{"schemaVersion":1}`), 0o600)
	_ = os.WriteFile(d.Path("other.txt"), []byte("private"), 0o600)
	var b bytes.Buffer
	if err := d.Backup(&b, day); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "new")
	if err := Restore(bytes.NewReader(b.Bytes()), to); err != nil {
		t.Fatal(err)
	}
	n, err := Open(to)
	if err != nil || n.Who("amina", pass) != Manager {
		t.Error("the user did not come back", err)
	}
	for _, f := range kept {
		x, _ := os.ReadFile(d.Path(f))
		y, _ := os.ReadFile(n.Path(f))
		if len(x) == 0 || !bytes.Equal(x, y) {
			t.Error(f, "changed on the way")
		}
	}
	if _, err := os.Stat(n.Path("other.txt")); err == nil {
		t.Error("it took a file that is not ours")
	}
	if Restore(bytes.NewReader(b.Bytes()), to) == nil {
		t.Error("it wrote over a folder in use")
	}
	tarred := func(name, body string) []byte {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		w := tar.NewWriter(z)
		_ = w.WriteHeader(&tar.Header{Name: name, Size: int64(len(body)), Mode: 0o600})
		_, _ = w.Write([]byte(body))
		_ = w.Close()
		_ = z.Close()
		return b.Bytes()
	}
	whole := b.Bytes()
	spoilt := bytes.Clone(whole)
	spoilt[len(spoilt)-6] ^= 1 // the checksum
	for name, raw := range map[string][]byte{"cut short": whole[:len(whole)-20], "spoilt": spoilt, "climbing": tarred("../users.json", "[]"), "another file": tarred("x.sh", "x"), "bad users": tarred(usersFile, "{"), "bad counts": tarred(CountsFile, "{"), "not one": []byte("hello"), "empty": nil} {
		to := filepath.Join(t.TempDir(), "x")
		if Restore(bytes.NewReader(raw), to) == nil {
			t.Error("restored one that was", name)
		}
		if _, err := os.Stat(to); err == nil {
			t.Error(name, "left something behind")
		}
	}
}
