package main

import (
	"flag"
	"fmt"
	"os"
	"reflect"
	"time"

	"github.com/hanzpo/kcrn/internal/hidio"
	"github.com/hanzpo/kcrn/internal/mouse"
)

type logged struct {
	hidio.Transport
	quiet bool
}

func (l logged) Write(b []byte) error {
	if !l.quiet {
		fmt.Printf("  > % x\n", trim(b))
	}
	return l.Transport.Write(b)
}

func (l logged) Read(buf []byte, timeout time.Duration) (int, error) {
	n, err := l.Transport.Read(buf, timeout)
	if n > 0 && !l.quiet {
		fmt.Printf("  < % x\n", trim(buf[:n]))
	}
	return n, err
}

func (l logged) SendFeature(b []byte) error {
	if !l.quiet {
		fmt.Printf("  F> % x\n", trim(b))
	}
	return l.Transport.SendFeature(b)
}

func (l logged) GetFeature(buf []byte) (int, error) {
	n, err := l.Transport.GetFeature(buf)
	if n > 0 && !l.quiet {
		fmt.Printf("  F< % x\n", trim(buf[:n]))
	}
	return n, err
}

func trim(b []byte) []byte {
	n := len(b)
	for n > 1 && b[n-1] == 0 {
		n--
	}
	return b[:n]
}

func main() {
	write := flag.Bool("write", false, "write back the values just read and check they did not change")
	quiet := flag.Bool("q", false, "do not print raw reports")
	flag.Parse()

	infos, err := hidio.Enumerate()
	if err != nil {
		fail(err)
	}
	cands := mouse.Candidates(infos)
	if len(cands) == 0 {
		fail(fmt.Errorf("no Keychron mouse interface found"))
	}
	for _, c := range cands {
		fmt.Printf("candidate %04x:%04x %q %s detect=%v\n", c.VID, c.PID, c.Product, c.Protocol, c.Detect)
	}
	c := cands[0]
	raw, err := hidio.OpenPath(c.Path)
	if err != nil {
		fail(err)
	}
	t := logged{Transport: raw, quiet: *quiet}
	p := c.Protocol
	if c.Detect {
		if p, err = mouse.Detect(t); err != nil {
			fail(err)
		}
	}
	m := mouse.Open(t, mouse.Config{Protocol: p})
	defer m.Close()
	if p == mouse.Proto8K || p == mouse.ProtoKCLite {
		step("base")
		b, err := m.Base8K()
		if err != nil {
			fail(err)
		}
		m.WorkMode = b.WorkMode
		fmt.Printf("%+v\n", b)
	}

	step("info")
	info, err := m.Info()
	if err != nil {
		fail(err)
	}
	fmt.Printf("fw %s vid %04x pid %04x mode %d battery %d%% profile %d/%d\n", info.Firmware, info.VID, info.PID, info.WorkMode, info.Power.Value, info.Profile, info.ProfileCount)
	fmt.Printf("dpi %+v\nrate %+v (%d Hz)\nsensor %+v\ndebounce %d sleep %d\nfeatures %+v\n", info.DPI, info.Rate, info.Rate.Hz(info.WorkMode), info.Sensor, info.Debounce, info.Sleep, info.Features)

	report := func(name string, v any, err error) {
		step(name)
		if err != nil {
			fmt.Println("error:", err)
			return
		}
		fmt.Printf("%+v\n", v)
	}
	fw, err := m.FirmwareVersion()
	report("firmware", fw, err)
	bonds, err := m.Bonds()
	report("bonds", bonds, err)
	sleep, err := m.Sleep()
	report("sleep", sleep, err)
	pair, perr := m.PairKey()
	report("pair key", pair, perr)
	light, err := m.Light()
	report("light", light, err)
	keys, err := m.Keys([]int{0, 1, 2, 3, 4, 8, 9, 10, 11, 13, 14}, false)
	report("keys", keys, err)

	if !*write || perr != nil {
		return
	}
	step("write same sensor, dpi, polling rate, per-key debounce")
	restore := func() {
		m.SetSensor(info.Sensor)
		m.SetDPI(info.DPI)
		m.SetPollRate(info.Rate)
		for k, v := range info.DebounceTable[:5] {
			m.SetKeyDebounce(k, v)
		}
	}
	check := func(err error) {
		if err != nil {
			fmt.Println("error:", err, "- restoring")
			restore()
			os.Exit(1)
		}
	}
	check(m.SetSensor(info.Sensor))
	check(m.SetDPI(info.DPI))
	check(m.SetPollRate(info.Rate))
	for k, v := range info.DebounceTable[:5] {
		check(m.SetKeyDebounce(k, v))
	}
	after, err := m.Info()
	check(err)
	want, got := *info, *after
	want.Power, got.Power = mouse.Power{}, mouse.Power{}
	if !reflect.DeepEqual(want, got) {
		fmt.Printf("changed:\n%+v\n%+v\nrestoring\n", want, got)
		restore()
		os.Exit(1)
	}
	fmt.Println("all unchanged")
	if pair.Time == 0 {
		return
	}
	step("write same pair key")
	if err := m.SetPairKey(pair); err != nil {
		fail(err)
	}
	again, err := m.PairKey()
	if err != nil {
		fail(err)
	}
	if again != pair {
		fmt.Printf("pair key changed: %+v, restoring\n", again)
		m.SetPairKey(pair)
		os.Exit(1)
	}
	fmt.Println("pair key unchanged")
}

func step(s string) { fmt.Printf("\n== %s\n", s) }

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mouseprobe:", err)
	os.Exit(1)
}
