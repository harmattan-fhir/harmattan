package deploy_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// release makes a small stand-in for a published release: a program that is a shell script, and its checksums.
func release(t *testing.T, version string) map[string][]byte {
	t.Helper()
	program := "#!/bin/sh\necho \"$0 $*\" >> \"$HOME/ran\"\n[ \"$1\" = version ] && echo 'harmattan " + version + ", rules x'\nexit 0\n"
	var raw bytes.Buffer
	z := gzip.NewWriter(&raw)
	w := tar.NewWriter(z)
	for name, text := range map[string]string{"harmattan": program, "LICENSE": "x"} {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(text))}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if w.Close() != nil || z.Close() != nil {
		t.Fatal("cannot make the archive")
	}
	files := map[string][]byte{}
	sums := ""
	for _, on := range []string{"linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64"} {
		name := "harmattan_" + version + "_" + on + ".tar.gz"
		files[name] = raw.Bytes()
		sums += fmt.Sprintf("%x  %s\n", sha256.Sum256(raw.Bytes()), name)
	}
	files["SHA256SUMS"] = []byte(sums)
	return files
}

type machine struct {
	t    *testing.T
	home string
	from string
}

func (m machine) run(args ...string) (string, error) {
	m.t.Helper()
	c := exec.Command("sh", append([]string{"install.sh"}, args...)...)
	c.Env = []string{"HOME=" + m.home, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "SHELL=/bin/zsh", "HARMATTAN_FROM=" + m.from}
	out, err := c.CombinedOutput()
	return string(out), err
}

func installable(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for Linux and macOS")
	}
}

func served(t *testing.T, files map[string][]byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.URL.Path)
		if ok := strings.HasPrefix(r.URL.Path, "/latest/download/") || strings.HasPrefix(r.URL.Path, "/download/v1.2.3/"); !ok || files[name] == nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(files[name])
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestInstallFromARelease(t *testing.T) {
	installable(t)
	m := machine{t, t.TempDir(), served(t, release(t, "1.2.3"))}
	for _, args := range [][]string{nil, {"--version", "1.2.3"}, {"--version", "v1.2.3"}} {
		out, err := m.run(args...)
		if err != nil || !strings.Contains(out, "harmattan 1.2.3") {
			t.Fatal(args, err, out)
		}
	}
	at := filepath.Join(m.home, ".local", "bin")
	if info, err := os.Stat(filepath.Join(at, "harmattan")); err != nil || info.Mode().Perm() != 0o755 {
		t.Error(info, err)
	}
	if ran, _ := os.ReadFile(filepath.Join(m.home, "ran")); !strings.Contains(string(ran), "doctor --fix") {
		t.Error("the install was never checked", string(ran))
	}
	if left, _ := os.ReadDir(at); len(left) != 1 {
		t.Error("it left files behind", left)
	}
}

func TestTheDemoClinicOpensOnlyWhenAskedFor(t *testing.T) {
	installable(t)
	m := machine{t, t.TempDir(), served(t, release(t, "1.2.3"))}
	ran := func() string { b, _ := os.ReadFile(filepath.Join(m.home, "ran")); return string(b) }
	for _, args := range [][]string{nil, {"--no-demo"}} { // a script has nobody to ask
		if out, err := m.run(args...); err != nil || strings.Contains(out, "Open it now") || strings.Contains(ran(), "harmattan demo") {
			t.Fatal(args, err, out, ran())
		}
	}
	if out, err := m.run("--demo"); err != nil || !strings.Contains(ran(), "harmattan demo") {
		t.Fatal(err, out, ran())
	}
	if left, _ := os.ReadDir(filepath.Join(m.home, ".local", "bin")); len(left) != 1 {
		t.Error("it left files behind", left)
	}
}

func TestInstallRefusesADamagedDownload(t *testing.T) {
	installable(t)
	files := release(t, "1.2.3")
	for name := range files {
		if name != "SHA256SUMS" {
			files[name] = append(bytes.Clone(files[name]), 0)
		}
	}
	m := machine{t, t.TempDir(), served(t, files)}
	out, err := m.run()
	if err == nil || !strings.Contains(out, "damaged") {
		t.Error(err, out)
	}
	if left, _ := os.ReadDir(filepath.Join(m.home, ".local", "bin")); len(left) != 0 {
		t.Error("a damaged download was kept", left)
	}
}

func TestInstallFromAFolderWithoutInternet(t *testing.T) {
	installable(t)
	dir := t.TempDir()
	for name, raw := range release(t, "1.2.3") {
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m := machine{t, t.TempDir(), "http://127.0.0.1:1"}
	to := filepath.Join(m.home, "a folder", "bin")
	if out, err := m.run("--from", dir, "--to", to, "--no-path"); err != nil {
		t.Fatal(err, out)
	}
	if _, err := os.Stat(filepath.Join(to, "harmattan")); err != nil {
		t.Error(err)
	}
	if ran, _ := os.ReadFile(filepath.Join(m.home, "ran")); strings.Contains(string(ran), "--fix") {
		t.Error("--no-path was ignored")
	}
}

func TestInstallSaysTheDownloadCanBeSlow(t *testing.T) {
	installable(t)
	out, err := machine{t, t.TempDir(), served(t, release(t, "1.2.3"))}.run()
	if err != nil || strings.Count(out, "several minutes") != 1 {
		t.Errorf("%v %s", err, out)
	}
	out, err = machine{t, t.TempDir(), served(t, release(t, "1.2.3"))}.run("--fly")
	if err == nil || strings.Contains(out, "several minutes") {
		t.Errorf("%v %s", err, out)
	}
}

func TestInstallExplainsWhatWentWrong(t *testing.T) {
	installable(t)
	url := served(t, release(t, "1.2.3"))
	home := t.TempDir()
	shut := filepath.Join(home, "shut")
	if err := os.Mkdir(shut, 0o500); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(home, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "harmattan"), []byte("#!/bin/sh\necho something else\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		from string
		args []string
		want string
	}{
		{"http://127.0.0.1:1", nil, "--from"}, {url, []string{"--version", "9.9.9"}, "9.9.9"}, {url, []string{"--version", "../x"}, "as a number, such as"}, {url, []string{"--to", shut}, "--to"},
		{url, []string{"--to", other}, "not Harmattan"}, {url, []string{"--fly"}, "--help"}, {url, []string{"--to"}, "needs a value"}, {url, []string{"--from", home}, "SHA256SUMS"},
	} {
		if os.Geteuid() == 0 && slicesHas(c.args, shut) {
			continue // the administrator can write anywhere
		}
		out, err := machine{t, home, c.from}.run(c.args...)
		if err == nil || !strings.Contains(out, c.want) || !strings.Contains(out, "Error: ") {
			t.Errorf("%v: %v %s", c.args, err, out)
		}
	}
}

func slicesHas(list []string, x string) bool {
	for _, l := range list {
		if l == x {
			return true
		}
	}
	return false
}

func TestUninstall(t *testing.T) {
	installable(t)
	m := machine{t, t.TempDir(), served(t, release(t, "1.2.3"))}
	if out, err := m.run(); err != nil {
		t.Fatal(out)
	}
	profile := filepath.Join(m.home, ".zshrc")
	if err := os.WriteFile(profile, []byte("alias a=b\nexport PATH=\"x:$PATH\" # Harmattan\nalias c=d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// What an update keeps, and the usage counts, on each system.
	mine := []string{".local/bin/harmattan.previous", ".config/harmattan/counts.json", "Library/Application Support/harmattan/counts.json"}
	for _, f := range append(mine, ".config/other/keep.json") {
		p := filepath.Join(m.home, f)
		if os.MkdirAll(filepath.Dir(p), 0o755) != nil || os.WriteFile(p, []byte("#!/bin/sh\necho 'harmattan 1.2.2, rules x'\n"), 0o755) != nil {
			t.Fatal("cannot write " + p)
		}
	}
	if out, err := m.run("--uninstall"); err != nil {
		t.Fatal(out)
	}
	if left, _ := os.ReadDir(filepath.Join(m.home, ".local", "bin")); len(left) != 0 {
		t.Error("it is still there")
	}
	for _, f := range mine[1:] {
		if _, err := os.Stat(filepath.Dir(filepath.Join(m.home, f))); err == nil {
			t.Errorf("%s was left behind", f)
		}
	}
	if _, err := os.Stat(filepath.Join(m.home, ".config/other/keep.json")); err != nil {
		t.Error("it removed a file of another program")
	}
	if raw, _ := os.ReadFile(profile); string(raw) != "alias a=b\nalias c=d\n" {
		t.Errorf("%q", raw)
	}
	if out, err := m.run("--uninstall"); err != nil || !strings.Contains(out, "not installed") {
		t.Error(err, out)
	}
}

func TestUninstallTakesOnlyWhatIsOurs(t *testing.T) {
	installable(t)
	m := machine{t, t.TempDir(), ""}
	at := filepath.Join(m.home, ".local", "bin")
	if err := os.MkdirAll(at, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, says string) {
		if err := os.WriteFile(filepath.Join(at, name), []byte("#!/bin/sh\necho '"+says+"'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("harmattan", "other 1.0")
	if out, err := m.run("--uninstall"); err == nil || !strings.Contains(out, "is not Harmattan") {
		t.Error(err, out)
	}
	if _, err := os.Stat(filepath.Join(at, "harmattan")); err != nil {
		t.Error("it removed another program")
	}
	if err := os.Remove(filepath.Join(at, "harmattan")); err != nil {
		t.Fatal(err)
	}
	write("harmattan.previous", "other 1.0")
	if out, err := m.run("--uninstall"); err == nil || !strings.Contains(out, "is not Harmattan") {
		t.Error(err, out)
	}
	if _, err := os.Stat(filepath.Join(at, "harmattan.previous")); err != nil {
		t.Error("it removed another program's file")
	}
	write("harmattan.previous", "harmattan 1.0.0, rules x")
	if out, err := m.run("--uninstall"); err != nil {
		t.Error(err, out)
	}
	if left, _ := os.ReadDir(at); len(left) != 0 {
		t.Error("the kept copy was left behind", left)
	}
}

// Some build machines have a terminal and nobody at it.
func TestABuildMachineIsNeverAsked(t *testing.T) {
	installable(t)
	raw, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `[ -z "${CI:-}" ] && [ -t 1 ]`) {
		t.Error("the question does not look for CI")
	}
}

// Half a script must do nothing, because a download can stop anywhere.
func TestInstallScriptIsSafeWhenCutShort(t *testing.T) {
	installable(t)
	raw, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	for cut := len(raw) - 12; cut > 0; cut -= len(raw) / 25 {
		c := exec.Command("sh")
		c.Stdin = bytes.NewReader(raw[:cut])
		c.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "HARMATTAN_FROM=http://127.0.0.1:1"}
		out, _ := c.CombinedOutput()
		if bytes.Contains(out, []byte("Getting")) {
			t.Fatalf("it ran when cut at %d: %s", cut, out)
		}
	}
	if left, _ := os.ReadDir(home); len(left) != 0 {
		t.Error("it wrote something", left)
	}
}

// macOS stops a program that a browser or app downloaded, so the installer says why and how to go on.
func TestAMacCopyFromABrowser(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS marks downloaded files")
	}
	usb := t.TempDir()
	for name, data := range release(t, "1.2.3") {
		if err := os.WriteFile(filepath.Join(usb, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	marked := filepath.Join(usb, "harmattan_1.2.3_darwin_"+runtime.GOARCH+".tar.gz")
	if out, err := exec.Command("xattr", "-w", "com.apple.quarantine", "0083;00000000;Safari;", marked).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	m := machine{t, t.TempDir(), ""}
	if out, err := m.run("--from", usb); err == nil || !strings.Contains(out, "xattr -d com.apple.quarantine") {
		t.Fatalf("the installer did not explain the block: %v\n%s", err, out)
	}
	if out, err := exec.Command("xattr", "-d", "com.apple.quarantine", marked).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if out, err := m.run("--from", usb); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// Setting up a server must not stop to offer the demo.
func TestTheServerInstallerNeverOffersTheDemo(t *testing.T) {
	raw, err := os.ReadFile("server.sh")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for l := range strings.Lines(string(raw)) {
		if strings.Contains(l, `sh "$installer"`) {
			if n++; !strings.Contains(l, "--no-demo") {
				t.Error(l)
			}
		}
	}
	if n == 0 {
		t.Error("the installer is no longer called")
	}
}
