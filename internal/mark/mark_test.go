package mark

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

var codes = regexp.MustCompile("\x1b\\[[?0-9;]*[A-Za-z]")

func TestTheInstallersShowTheSameMark(t *testing.T) {
	for _, f := range []string{"install.sh", "install.ps1"} {
		raw, err := os.ReadFile("../../deploy/" + f)
		if err != nil || !strings.Contains(string(raw), pixels) {
			t.Errorf("%s does not hold this mark: %v", f, err)
		}
	}
}

func TestBannerWithoutColourIsPlainText(t *testing.T) {
	var plain, colour bytes.Buffer
	Banner(&plain, false, "1.2.3")
	Banner(&colour, true, "1.2.3")
	if strings.Contains(plain.String(), "\x1b") || !strings.Contains(plain.String(), "Harmattan 1.2.3") {
		t.Errorf("%q", plain.String())
	}
	same := strings.NewReplacer("▀", "█", "▄", "█") // colour can show two shades in one cell, and plain text cannot
	if got := codes.ReplaceAllString(colour.String(), ""); same.Replace(got) != same.Replace(plain.String()) {
		t.Errorf("colour changes the picture:\n%s\n%s", got, plain.String())
	}
	for l := range strings.Lines(plain.String()) {
		if n := len([]rune(l)); n > 80 {
			t.Errorf("a line is %d wide", n)
		}
	}
}

func TestDrawShowsTheRealProgress(t *testing.T) {
	for _, c := range []struct {
		got, total int64
		secs       float64
		done       bool
		want       []string
	}{
		{0, 0, 0, false, []string{"Connecting"}},
		{5_000_000, 0, 1, false, []string{"5.0 MB so far"}},
		{1_000_000, 4_000_000, 10, false, []string{"25%", "1.0 of 4.0 MB, 30 seconds left"}},
		{1_000_000, 34_000_000, 25, false, []string{"2%", "about 14 minutes left"}},
		{3_999_999, 4_000_000, 10, false, []string{"99%", "a second left"}},
		{4_000_000, 4_000_000, 10, true, []string{"100%", "4.0 MB downloaded"}},
		{9_000_000, 4_000_000, 10, false, []string{"100%"}},
	} {
		s := codes.ReplaceAllString(frame("1.2.3", c.got, c.total, c.secs, 7, c.done), "")
		for _, w := range c.want {
			if !strings.Contains(s, w) {
				t.Errorf("%d of %d: no %q in\n%s", c.got, c.total, w, s)
			}
		}
		if n := strings.Count(s, "\n"); n != 8 {
			t.Errorf("%d of %d: %d lines", c.got, c.total, n)
		}
	}
}

func TestWatchPassesEveryByteAndShowsTheCursorAgain(t *testing.T) {
	for _, ok := range []bool{true, false} {
		var out bytes.Buffer
		r, end := Watch(&out, "1.2.3", strings.NewReader("abcdef"), 6)
		time.Sleep(150 * time.Millisecond)
		b, err := io.ReadAll(r)
		end(ok)
		if string(b) != "abcdef" || err != nil {
			t.Errorf("%q %v", b, err)
		}
		s := out.String()
		if strings.LastIndex(s, "\x1b[?25h") < strings.LastIndex(s, "\x1b[?25l") || strings.Contains(s, "downloaded") != ok {
			t.Errorf("ended %v: %q", ok, s)
		}
	}
}
