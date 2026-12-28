package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	chunk      = 176400 // 4 s: what the MPC was tuned on
	xfade      = 14336
	maxSeconds = 360
	silence    = 0.001
)

// A split says which engine stems make each file. nil parts = everything not named by the others.
type part struct {
	name string
	from []string
}
type split struct {
	name  string
	parts []part
}

const maxSplits = 6

// names are the stems a model gives, what is left over included.
func (m model) names() []string {
	if m.Rest == "" {
		return m.Stems
	}
	return append(append([]string(nil), m.Stems...), m.Rest)
}

// list names what a split gives: "Drums, bass, vocals".
func list(names ...string) string {
	usual := []string{"Drums", "Bass", "Vocals", "Guitar", "Piano"} // then the rest, as the model has it
	names = slices.Clone(names)
	place := func(n string) int {
		if i := slices.Index(usual, n); i >= 0 {
			return i
		}
		return len(usual)
	}
	slices.SortStableFunc(names, func(a, b string) int { return place(a) - place(b) })
	return names[0] + strings.ToLower(strings.Join(append([]string{""}, names[1:]...), ", "))
}

func only(n string) split { return split{n, []part{{n, []string{n}}}} }

func (m model) has(names ...string) bool {
	for _, n := range names {
		if !slices.Contains(m.names(), n) {
			return false
		}
	}
	return true
}

// splits are the choices a model allows, at most maxSplits.
func (m model) splits() (l []split) {
	names := m.names()
	all := split{list(names...), nil}
	for _, n := range names {
		all.parts = append(all.parts, part{n, []string{n}})
	}
	if m.has("Drums", "Bass", "Vocals") && len(names) > 4 {
		four := []part{{"Drums", []string{"Drums"}}, {"Bass", []string{"Bass"}}, {"Vocals", []string{"Vocals"}}, {"Other", nil}}
		return []split{all, {list("Drums", "Bass", "Vocals", "Other"), four}, {list("Vocals", "Music"), []part{four[2], {"Music", nil}}}, only("Drums"), only("Bass"), only("Vocals")}
	}
	l = append(l, all)
	for _, n := range names {
		if len(names) > 1 && len(l) < maxSplits {
			l = append(l, only(n))
		}
	}
	return
}

type stem struct{ l, r []float32 }

func (s stem) peak() float32 {
	var p float32
	for i := range s.l {
		p = max(p, s.l[i], -s.l[i], s.r[i], -s.r[i])
	}
	return p
}

// mix adds the engine's stems up into the files a split asks for.
func mix(sp split, names []string, in []stem) []stem {
	named := map[string]bool{}
	for _, p := range sp.parts {
		for _, n := range p.from {
			named[n] = true
		}
	}
	out := make([]stem, len(sp.parts))
	for pi, p := range sp.parts {
		var use []int
		for i, n := range names {
			want := p.from == nil && !named[n]
			for _, f := range p.from {
				want = want || f == n
			}
			if want {
				use = append(use, i)
			}
		}
		if len(use) == 1 {
			out[pi] = in[use[0]]
			continue
		}
		o := stem{make([]float32, len(in[0].l)), make([]float32, len(in[0].l))}
		for _, i := range use {
			for k := range o.l {
				o.l[k] += in[i].l[k]
				o.r[k] += in[i].r[k]
			}
		}
		out[pi] = o
	}
	return out
}

func chunks(frames int64) int {
	if frames <= chunk {
		return 1
	}
	return int(math.Ceil(float64(frames-xfade) / float64(chunk-xfade)))
}

func memAvailableMB() int {
	b, _ := os.ReadFile("/proc/meminfo")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 1 && f[0] == "MemAvailable:" {
			n, _ := strconv.Atoi(f[1])
			return n / 1024
		}
	}
	return 1 << 20 // not Linux: no check
}

type made struct{ Path, Name string }

// separate runs the whole job and returns the files it made and the stems left out for being silent.
func separate(ctx context.Context, dir string, m model, sp split, src, to, base string, taken map[string]bool, progress func(float64, time.Duration, string)) (files []made, silent []string, err error) {
	w, err := wavHeader(src)
	if err != nil {
		return nil, nil, err
	}
	if w.seconds() > maxSeconds {
		return nil, nil, fmt.Errorf("too long: the limit is %d minutes", maxSeconds/60)
	}
	if need := 550 + int(m.Size/1e6) + int(w.seconds()/60*450); memAvailableMB() < need {
		return nil, nil, fmt.Errorf("not enough free memory: %d MB needed", need)
	}
	work, err := os.MkdirTemp(dir, "work-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(work)
	progress(0, 0, "Reading")
	l, r, err := readStereo(src)
	if err != nil {
		return nil, nil, err
	}
	in := filepath.Join(work, "in.wav")
	if err = writeWav(in, l, r, true, 1); err != nil {
		return nil, nil, err
	}
	frames := len(l)
	l, r = nil, nil
	if err = runEngine(ctx, dir, m, in, filepath.Join(work, "out.wav"), chunks(int64(frames)), func(p float64, left time.Duration) { progress(0.01+0.96*p, left, "Separating") }); err != nil {
		return nil, nil, err
	}
	progress(0.97, 0, "Saving")
	raw := make([]stem, len(m.Stems))
	for i := range raw {
		p := filepath.Join(work, fmt.Sprintf("out_stem_%d.wav", i))
		if len(raw) == 1 {
			p = filepath.Join(work, "out.wav")
		}
		if raw[i].l, raw[i].r, err = readStereo(p); err != nil {
			return nil, nil, fmt.Errorf("the engine's output is missing: %w", err)
		}
		if len(raw[i].l) != frames {
			return nil, nil, errors.New("the engine's output has the wrong length")
		}
		os.Remove(p)
	}
	if m.Rest != "" {
		if l, r, err = readStereo(in); err != nil {
			return nil, nil, err
		}
		for _, o := range raw {
			for i := range l {
				l[i] -= o.l[i]
				r[i] -= o.r[i]
			}
		}
		raw = append(raw, stem{l, r})
	}
	out := mix(sp, m.names(), raw)
	// one gain for all of them, so they still add up to the original
	var top float32
	for _, o := range out {
		top = max(top, o.peak())
	}
	gain := float32(1)
	if top > 1 {
		gain = 1 / top
	}
	base = strings.Trim(strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, base), " .")
	if base == "" {
		base = "Sample"
	}
	folder, suffix, err := newFolder(to, base, func(suffix string) bool {
		for _, p := range sp.parts {
			if taken[base+" "+p.name+suffix] {
				return false
			}
		}
		return true
	})
	if err != nil {
		return nil, nil, err
	}
	for i, o := range out {
		if ctx.Err() != nil {
			err = ctx.Err()
			break
		}
		if o.peak() < silence {
			silent = append(silent, sp.parts[i].name)
			continue
		}
		f := made{Name: base + " " + sp.parts[i].name + suffix}
		f.Path = filepath.Join(folder, f.Name+".wav")
		if err = writeWav(f.Path, o.l, o.r, false, gain); err != nil {
			break
		}
		files = append(files, f)
	}
	if err != nil || len(files) == 0 { // the folder is this job's own, made just above
		os.RemoveAll(folder)
	}
	if err == nil && len(files) == 0 {
		err = errors.New("nothing found: every stem asked for is silent")
	}
	return files, silent, err
}

// newFolder makes a folder for one split. The suffix that makes it new also goes on the stems' names, so that each has a name
// of its own in the pool, the same as its file's.
func newFolder(in, base string, free func(suffix string) bool) (path, suffix string, err error) {
	if err := os.MkdirAll(in, 0755); err != nil {
		return "", "", fmt.Errorf("can't save the stems: %w", err)
	}
	for i := 1; i < 1000; i++ {
		if i > 1 {
			suffix = fmt.Sprintf(" %d", i)
		}
		if !free(suffix) {
			continue
		}
		path = filepath.Join(in, base+suffix)
		if err = os.Mkdir(path, 0755); err == nil || !os.IsExist(err) {
			return
		}
	}
	return "", "", errors.New("too many splits of this sample")
}

func runEngine(ctx context.Context, dir string, m model, in, out string, n int, progress func(float64, time.Duration)) error {
	args := []string{filepath.Join(dir, "bs_roformer-cli"), m.path(filepath.Join(dir, "models")), in, out, "--chunk-size", strconv.Itoa(chunk), "--overlap", "1"}
	if ts, err := exec.LookPath("taskset"); err == nil && runtime.NumCPU() >= 8 {
		args = append([]string{ts, "f0"}, args...) // the four fast cores
	}
	c := exec.Command(args[0], args[1:]...)
	c.Env = append(os.Environ(), "BSR_FORCE_CPU=1", "BSR_THREADS=4", "BSR_PIN=4,5,6,7", "BSR_XFADE="+strconv.Itoa(xfade))
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	log := &tail{}
	c.Stdout, c.Stderr = log, log
	if err := c.Start(); err != nil {
		return fmt.Errorf("the engine didn't start: %w", err)
	}
	syscall.Setpriority(syscall.PRIO_PGRP, c.Process.Pid, 10)
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	start := time.Now()
	pace := &pace{n: n}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				return fmt.Errorf("the engine stopped: %v: %s", err, log.last())
			}
			return nil
		case <-ctx.Done():
			syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
			<-done
			return ctx.Err()
		case <-tick.C:
			progress(pace.at(time.Since(start), log.percent()))
		}
	}
}

// pace turns the engine's reports, which come once per chunk, into a steady percentage and the time left. It measures
// this MPC on this run: until the first chunk is done there is no time to show.
type pace struct {
	n, done int
	at0     time.Duration // when the last chunk finished
	each    time.Duration
}

func (p *pace) at(t time.Duration, engine float64) (float64, time.Duration) {
	if d := int(math.Round(engine * float64(p.n))); d > p.done {
		p.done, p.at0, p.each = d, t, t/time.Duration(d)
	}
	in := (t - p.at0).Seconds()
	part := in / (in + 10) // no measure yet: creep, never arriving
	var left time.Duration
	if p.each > 0 {
		part = min(in/p.each.Seconds(), 0.98)
		left = max(time.Second, time.Duration(p.n-p.done)*p.each-(t-p.at0))
	}
	if p.done >= p.n {
		return 1, 0
	}
	return (float64(p.done) + 0.98*part) / float64(p.n), left
}

// tail keeps the end of the engine's output.
type tail struct {
	b  []byte
	mu sync.Mutex
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b = append([]byte(nil), t.b[len(t.b)-2048:]...)
	}
	return len(p), nil
}

func (t *tail) percent() float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := bytes.LastIndex(t.b, []byte(" %"))
	if i < 0 {
		return 0
	}
	j := i
	for j > 0 && t.b[j-1] >= '0' && t.b[j-1] <= '9' {
		j--
	}
	n, _ := strconv.Atoi(string(t.b[j:i]))
	return float64(n) / 100
}

func (t *tail) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	f := strings.FieldsFunc(string(t.b), func(r rune) bool { return r == '\n' || r == '\r' })
	if len(f) == 0 {
		return ""
	}
	return strings.TrimSpace(f[len(f)-1])
}
