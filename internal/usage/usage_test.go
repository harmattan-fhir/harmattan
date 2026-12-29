package usage

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

var day = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func results() []rules.Result {
	return []rules.Result{{Record: "ZZfile.json", Kind: "Patient", Answer: rules.Reject, Findings: []rules.Finding{
		{Rule: rules.Rule{Code: "NG-ID-001", Answer: rules.Reject}, Where: "ZZwhere", Detail: "ZZdetail"},
		{Rule: rules.Rule{Code: "ZZ-KANO-1", Answer: rules.Flag, From: "ZZkano"}},
		{Rule: rules.Rule{Code: "FHIR-001", Answer: rules.Reject}},
	}}}
}

func pack() *rules.Pack { return &rules.Pack{Owner: map[string]string{"NG-ID-001": "ng-national"}} }

func TestCounts(t *testing.T) {
	s := At(filepath.Join(t.TempDir(), "new", "counts.json"))
	if !s.Add("check", "1", pack(), results(), time.Second, day) || s.Add("check", "1", pack(), results(), time.Millisecond, day) {
		t.Error("the first count, and only the first, should be announced")
	}
	c, err := s.Read()
	if err != nil || c.Runs["check"] != 2 || c.Records["reject"] != 2 || c.Rules["NG-ID-001"]["reject"] != 2 || c.Rules["FHIR-001"]["reject"] != 2 || c.Rules["other packs"]["flag"] != 2 || c.Since != "2026-12-28" || Total(c.Time) != 2 {
		t.Errorf("%+v %v", c, err)
	}
	raw, _ := os.ReadFile(s.Path())
	if strings.Contains(string(raw), "ZZ") {
		t.Errorf("the counts hold more than they may: %s", raw)
	}
	if info, err := os.Stat(s.Path()); err != nil || info.Mode().Perm() != 0o600 {
		t.Error("other people can read the counts")
	}
}

func TestOffAndClear(t *testing.T) {
	s := At(filepath.Join(t.TempDir(), "counts.json"))
	s.Add("check", "1", pack(), results(), 0, day)
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Read(); Total(c.Runs) != 0 || c.Off {
		t.Errorf("%+v", c)
	}
	s.Add("check", "1", pack(), results(), 0, day)
	if err := s.Switch(true); err != nil {
		t.Fatal(err)
	}
	s.Add("check", "1", pack(), results(), 0, day)
	_ = s.Clear()
	if c, _ := s.Read(); !c.Off || Total(c.Runs) != 0 || c.Since != "" {
		t.Errorf("off should stay off and hold nothing: %+v", c)
	}
	if err := s.Switch(false); err != nil {
		t.Fatal(err)
	}
	if !s.Add("check", "1", pack(), results(), 0, day) {
		t.Error("on again should count again")
	}
}

func TestDamaged(t *testing.T) {
	s := At(filepath.Join(t.TempDir(), "counts.json"))
	for _, bad := range []string{"", "{", "[]", `{"schemaVersion":9}`} {
		if err := os.WriteFile(s.Path(), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if s.Add("check", "1", pack(), results(), 0, day) {
			t.Errorf("%q: counted", bad)
		}
		if _, err := s.Read(); err == nil {
			t.Errorf("%q: read", bad)
		}
		if raw, _ := os.ReadFile(s.Path()); string(raw) != bad {
			t.Errorf("%q: written over without being asked", bad)
		}
		if s.Clear() != nil {
			t.Errorf("%q: cannot be cleared", bad)
		}
	}
	if err := os.WriteFile(s.Path(), []byte(`{"schemaVersion":1,"runs":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Add("check", "1", pack(), results(), 0, day)
	if c, err := s.Read(); err != nil || c.Runs["check"] != 1 {
		t.Errorf("%+v %v", c, err)
	}
}

func TestNothingLostAtOnce(t *testing.T) {
	s := At(filepath.Join(t.TempDir(), "counts.json"))
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { s.Add("check", "1", pack(), results(), 0, day) })
	}
	wg.Wait()
	if c, err := s.Read(); err != nil || c.Runs["check"] != 10 {
		t.Errorf("%d of 10 kept, %v", c.Runs["check"], err)
	}
	if left, _ := filepath.Glob(s.Path() + ".lock"); len(left) > 0 {
		t.Error("a lock was left behind")
	}
}

func TestNowhereToKeep(t *testing.T) {
	var s Store
	if s.Add("check", "1", pack(), results(), 0, day) || s.Clear() == nil || s.Path() != "" {
		t.Error("the empty store should keep nothing and say so")
	}
	t.Setenv("HARMATTAN_COUNTS", "off")
	if Open().Path() != "" {
		t.Error("HARMATTAN_COUNTS=off was ignored")
	}
}
