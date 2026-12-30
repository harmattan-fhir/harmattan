// Package update replaces this program with a newer release, only when a person asks. It checks the download,
// tries the new copy before using it, and keeps the old one. See docs/adr/0003-updates.md.
package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Releases is where published releases are.
const Releases = "https://github.com/harmattan-fhir/harmattan/releases"

const largest = 200 << 20 // no release is near this size

// Copy is the installed program, and where to look for a newer one.
type Copy struct {
	Exe, Version, System, CPU string
	Releases                  string
	Watch                     func(r io.Reader, version string, total int64) (io.Reader, func(ok bool)) // draws the download; nil says it in words
	From                      string                                                                    // a folder of release files, for machines without internet
	Out                       io.Writer
}

// Newer gives the version to move to, or "" when this is the newest.
func (c Copy) Newer() (string, error) {
	version, _, _, err := c.newest()
	if err != nil || !newer(version, c.Version) {
		return "", err
	}
	return version, nil
}

// Update moves to the newest release. Whatever goes wrong, the copy that works stays.
func (c Copy) Update() error {
	if err := c.owned(); err != nil {
		return err
	}
	version, file, sum, err := c.newest()
	if err != nil {
		return err
	}
	if version == c.Version {
		fmt.Fprintf(c.Out, "Harmattan %s is the newest release.\n", c.Version)
		return nil
	}
	if !newer(version, c.Version) {
		fmt.Fprintf(c.Out, "This copy, %s, is newer than the newest release there, %s. Nothing was changed.\n", c.Version, version)
		return nil
	}
	if c.Watch == nil || c.From != "" {
		fmt.Fprintf(c.Out, "Getting %s\nOn a slow connection this can take several minutes.\n", file)
	}
	raw, err := c.get("download/v"+version+"/", file, largest)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != sum {
		return errors.New("the download is damaged or was changed, so nothing was installed. Try again. If it happens twice, tell us")
	}
	program, err := c.unpack(raw)
	if err != nil {
		return err
	}
	return c.use(program, version)
}

// Back returns to the copy that the last update replaced.
func (c Copy) Back() error {
	if err := c.owned(); err != nil {
		return err
	}
	program, err := os.ReadFile(c.previous())
	if err != nil {
		return errors.New("there is no earlier copy to go back to")
	}
	return c.use(program, "")
}

// use tries a program beside this one, then puts it in place. An empty version takes whatever it says it is.
func (c Copy) use(program []byte, version string) error {
	work, err := os.MkdirTemp(filepath.Dir(c.Exe), ".harmattan-")
	if err != nil {
		return errors.New("cannot write beside this program. Run the same command as the person who installed it, or with sudo")
	}
	defer os.RemoveAll(work)
	next, before := filepath.Join(work, filepath.Base(c.Exe)), filepath.Join(work, "rules.json")
	if err := os.WriteFile(next, program, 0o755); err != nil {
		return errors.New("cannot write the new copy. Is the disk full?")
	}
	said, err := exec.Command(next, "version").Output()
	words := strings.Fields(strings.ReplaceAll(string(said), ",", " "))
	if err != nil || len(words) < 2 || words[0] != "harmattan" || version != "" && words[1] != version {
		return fmt.Errorf("the new copy does not run here as Harmattan %s, so nothing was changed", version)
	}
	if err := exec.Command(next, "try").Run(); err != nil {
		return errors.New("the new copy did not pass its built-in cases here, so nothing was changed")
	}
	saved, _ := exec.Command(c.Exe, "rules", "--json").Output()
	compared := os.WriteFile(before, saved, 0o600) == nil && len(saved) > 0
	if err := c.swap(next); err != nil {
		return err
	}
	fmt.Fprintf(c.Out, "Passed every built-in case. Harmattan %s is now %s.\n", c.Version, words[1])
	if compared {
		if changes, err := exec.Command(c.Exe, "rules", "--compare", before).Output(); err == nil {
			fmt.Fprintf(c.Out, "\n%s\n", bytes.TrimSpace(changes))
		}
	}
	fmt.Fprintln(c.Out, "\nRestart any Harmattan page that is running. To undo this: harmattan update --back")
	return nil
}

// swap keeps the old copy beside the new one. The last step is one move, so a power cut leaves one or the other.
func (c Copy) swap(next string) error {
	old := c.previous()
	_ = os.Remove(old)
	failed := errors.New("cannot replace this program, so nothing was changed")
	if c.System == "windows" { // a running program can be moved there, but not replaced
		if os.Rename(c.Exe, old) != nil {
			return failed
		}
		if os.Rename(next, c.Exe) != nil {
			_ = os.Rename(old, c.Exe)
			return failed
		}
		return nil
	}
	if os.Link(c.Exe, old) != nil {
		raw, err := os.ReadFile(c.Exe)
		if err != nil || os.WriteFile(old, raw, 0o755) != nil {
			return failed
		}
	}
	if os.Rename(next, c.Exe) != nil {
		return failed
	}
	return nil
}

func (c Copy) previous() string {
	end := filepath.Ext(c.Exe)
	if end != ".exe" {
		end = ""
	}
	return strings.TrimSuffix(c.Exe, end) + ".previous" + end
}

// owned refuses copies that something else looks after.
func (c Copy) owned() error {
	dir := filepath.ToSlash(filepath.Dir(c.Exe))
	switch {
	case c.System == "linux" && dir == "/":
		return errors.New("this copy is inside a container image. Move to a newer image instead")
	case strings.Contains(dir, "/Cellar/"), strings.HasPrefix(dir, "/nix/"), dir == "/usr/bin":
		return errors.New("a package manager installed this copy. Update it there")
	case strings.HasSuffix(c.Version, "-dev"):
		return errors.New("this copy was built from source. Update the code and build it again, or use the installer")
	}
	return nil
}

// newest reads the published list, which names every file and so the newest version too.
func (c Copy) newest() (version, file, sum string, err error) {
	raw, err := c.get("latest/download/", "SHA256SUMS", 1<<20)
	if err != nil {
		return "", "", "", err
	}
	end := `\.tar\.gz`
	if c.System == "windows" {
		end = `\.zip`
	}
	m := regexp.MustCompile(`(?m)^([0-9a-f]{64})  (harmattan_([0-9][0-9A-Za-z.-]*)_` + c.System + "_" + c.CPU + end + `)\r?$`).FindSubmatch(raw)
	if m == nil {
		return "", "", "", fmt.Errorf("there is no Harmattan for %s/%s in that release", c.System, c.CPU)
	}
	return string(m[3]), string(m[2]), string(m[1]), nil
}

func (c Copy) get(at, name string, most int64) ([]byte, error) {
	var from io.ReadCloser
	var body io.Reader
	end := func(bool) {}
	if c.From != "" {
		f, err := os.Open(filepath.Join(c.From, name))
		if err != nil {
			return nil, fmt.Errorf("cannot get %s from that folder. Copy it there from the release", name)
		}
		from, body = f, f
	} else {
		safe := func(u *url.URL) bool { return u.Scheme == "https" || u.Hostname() == "127.0.0.1" }
		u, err := url.Parse(c.Releases + "/" + at + name)
		if err != nil || !safe(u) {
			return nil, errors.New("updates come over https only")
		}
		web := http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if !safe(r.URL) || len(via) > 5 {
				return errors.New("unsafe redirect")
			}
			return nil
		}}
		res, err := web.Get(u.String())
		if err != nil {
			return nil, fmt.Errorf("cannot get %s. Check the internet connection and this machine's clock, or use --from with a folder", name)
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			return nil, fmt.Errorf("cannot get %s: the release page answered %d", name, res.StatusCode)
		}
		from, body = res.Body, res.Body
		if version, ok := strings.CutPrefix(at, "download/v"); ok && c.Watch != nil {
			body, end = c.Watch(res.Body, strings.TrimSuffix(version, "/"), res.ContentLength)
		}
	}
	defer from.Close()
	raw, err := io.ReadAll(io.LimitReader(body, most+1))
	end(err == nil && int64(len(raw)) <= most)
	if err != nil || int64(len(raw)) > most {
		return nil, fmt.Errorf("cannot get all of %s. Try again", name)
	}
	return raw, nil
}

// unpack takes the program out of a release archive, and nothing else.
func (c Copy) unpack(raw []byte) ([]byte, error) {
	broken := errors.New("the archive holds no program, so nothing was changed")
	if c.System == "windows" {
		z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return nil, broken
		}
		f, err := z.Open("harmattan.exe")
		if err != nil {
			return nil, broken
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, largest))
	}
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, broken
	}
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if err != nil {
			return nil, broken
		}
		if h.Name == "harmattan" && h.Typeflag == tar.TypeReg {
			return io.ReadAll(io.LimitReader(t, largest))
		}
	}
}

// newer says whether a comes after b. A version with a dash, such as 0.2.0-rc.1, comes before the same one without.
func newer(a, b string) bool {
	x, early, _ := strings.Cut(a, "-")
	y, late, _ := strings.Cut(b, "-")
	p, q := strings.Split(x, "."), strings.Split(y, ".")
	for i := range min(len(p), len(q)) {
		m, _ := strconv.Atoi(p[i])
		n, _ := strconv.Atoi(q[i])
		if m != n {
			return m > n
		}
	}
	if early == "" || late == "" {
		return early == "" && late != ""
	}
	return early > late
}
