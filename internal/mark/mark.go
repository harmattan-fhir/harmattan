// Package mark draws the Harmattan mark in a terminal: still, or settling out of dust while something downloads.
package mark

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// pixels is the mark, a row at a time. The two installers hold the same text, because they run before this program is here.
const pixels = "#............../###............/###............/###............/###............/####.....#...../######...###.../#######..####../###############/###..####..####/###...###...###/###...###...###/###...###...###/###...###...###/###...###...###/###...###...###"

const (
	high = 16
	from = 5 // where the mark starts, so that dust can blow past both sides
	wide = 26
)

type dot struct{ x, y int }

var rows = strings.Split(pixels, "/")

// shade is lighter at the top of the mark.
func shade(y int) int {
	switch {
	case y < 5:
		return 183
	case y < 10:
		return 141
	}
	return 99
}

// row writes one line of text cells. Each cell holds two pixels, one above the other.
func row(b *strings.Builder, r, width int, colour bool, at func(x, y int) int) {
	for x := range width {
		top, low := at(x, 2*r), at(x, 2*r+1)
		cell, code := " ", ""
		switch {
		case top != 0 && top == low:
			cell, code = "█", fmt.Sprintf("38;5;%d", top)
		case top != 0 && low != 0 && colour:
			cell, code = "▀", fmt.Sprintf("38;5;%d;48;5;%d", top, low)
		case top != 0 && low != 0:
			cell = "█"
		case top != 0:
			cell, code = "▀", fmt.Sprintf("38;5;%d", top)
		case low != 0:
			cell, code = "▄", fmt.Sprintf("38;5;%d", low)
		}
		b.WriteString(paint(cell, code, colour))
	}
}

func paint(t, code string, colour bool) string {
	if !colour || code == "" {
		return t
	}
	return "\x1b[" + code + "m" + t + "\x1b[0m"
}

// Banner shows the mark beside the name and version. Without colour it is plain text, for a log.
func Banner(w io.Writer, colour bool, version string) {
	var b strings.Builder
	b.WriteString("\n")
	for r := range high / 2 {
		b.WriteString("  ")
		row(&b, r, len(rows[0]), colour, func(x, y int) int {
			if rows[y][x] == '#' {
				return shade(y)
			}
			return 0
		})
		switch r {
		case 3:
			b.WriteString("   " + paint("Harmattan", "1;38;5;141", colour) + " " + version)
		case 4:
			b.WriteString("   FHIR testing, built for Nigeria.")
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	_, _ = io.WriteString(w, b.String())
}

// frame draws one moment of a download. The numbers are the real ones. It draws what install.sh draws.
func frame(version string, got, total int64, secs float64, n int, done bool) string {
	part := 0.0
	if done {
		part = 1
	} else if total > 0 {
		part = min(1, float64(got)/float64(total))
	}
	// The mark settles from the ground up, as many pixels as the download has earned.
	var spots []dot
	for y := high - 1; y >= 0; y-- {
		for i := range len(rows[y]) {
			if x := (i*7 + (y+1)*4) % len(rows[y]); rows[y][x] == '#' {
				spots = append(spots, dot{x + from, y})
			}
		}
	}
	dots := map[dot]int{}
	for _, d := range spots[:int(part*float64(len(spots))+0.0001)] {
		dots[d] = shade(d.y)
	}
	for g := 1; g <= 22 && !done; g++ { // each grain keeps its speed, and dips a little as it goes
		x := int(float64(g*g*7)+float64(n)*(0.5+float64(g%5)*0.27)) % wide
		d := dot{x, (g*5 + (x+1+g*3)/8) % high}
		if dots[d] == 0 {
			dots[d] = []int{44, 140, 103, 140, 103, 140}[g%6]
		}
	}
	const bar = 30
	full := int(part*bar + 0.0001)
	line := "\x1b[38;5;141m" + strings.Repeat("█", full) + "\x1b[38;5;103m" + strings.Repeat("░", bar-full) + "\x1b[0m"
	mb := func(n int64) string { return fmt.Sprintf("%.1f", float64(n)/1e6) }
	first, second := "Connecting", ""
	switch {
	case done:
		first, second = line+" 100%", mb(got)+" MB downloaded"
	case total > 0:
		first, second = fmt.Sprintf("%s %d%%", line, int(part*100)), mb(got)+" of "+mb(total)+" MB"
		if secs > 2 && got > 0 {
			second += ", " + left(float64(max(0, total-got))*secs/float64(got))
		}
	case got > 0:
		first = mb(got) + " MB so far"
	}
	var b strings.Builder
	for r := range high / 2 {
		b.WriteString("\r")
		row(&b, r, wide, true, func(x, y int) int { return dots[dot{x, y}] })
		b.WriteString("  ")
		switch r {
		case 2:
			b.WriteString(paint("Harmattan", "1;38;5;141", true) + " " + version)
		case 4:
			b.WriteString(first)
		case 5:
			b.WriteString(second)
		}
		b.WriteString("\x1b[K\n")
	}
	return b.String()
}

func left(secs float64) string {
	switch m := int(secs/60 + 0.5); {
	case secs < 2:
		return "a second left"
	case secs < 60:
		return fmt.Sprintf("%d seconds left", int(secs))
	case m == 1:
		return "about 1 minute left"
	default:
		return fmt.Sprintf("about %d minutes left", m)
	}
}

type counted struct {
	io.Reader
	n atomic.Int64
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.Reader.Read(b)
	c.n.Add(int64(n))
	return n, err
}

// Watch draws a download as it is read. Call end when it is over, with whether it worked.
func Watch(w io.Writer, version string, r io.Reader, total int64) (io.Reader, func(ok bool)) {
	c, began := &counted{Reader: r}, time.Now()
	stop, stopped := make(chan struct{}), make(chan struct{})
	ended := make(chan os.Signal, 1)
	signal.Notify(ended, os.Interrupt, syscall.SIGTERM)
	n := 0
	draw := func(done bool) {
		if n > 0 {
			_, _ = io.WriteString(w, "\x1b[8A")
		}
		_, _ = io.WriteString(w, frame(version, c.n.Load(), total, time.Since(began).Seconds(), n, done))
		n++
	}
	_, _ = io.WriteString(w, "\x1b[?25l")
	draw(false)
	go func() {
		defer close(stopped)
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				draw(false)
			case <-ended: // the person stopped it: give the cursor back first
				_, _ = io.WriteString(w, "\x1b[?25h\n")
				os.Exit(130)
			case <-stop:
				return
			}
		}
	}()
	return c, func(ok bool) {
		signal.Stop(ended)
		close(stop)
		<-stopped
		if ok {
			draw(true)
		}
		_, _ = io.WriteString(w, "\x1b[?25h\n")
	}
}
