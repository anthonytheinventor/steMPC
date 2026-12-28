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
	chunkTime  = 13.6 // seconds per chunk, measured on a Live III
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

var splits = []split{
	{"6 stems", []part{{"Drums", []string{"Drums"}}, {"Bass", []string{"Bass"}}, {"Vocals", []string{"Vocals"}}, {"Guitar", []string{"Guitar"}}, {"Piano", []string{"Piano"}}, {"Other", []string{"Other"}}}},
	{"4 stems", []part{{"Drums", []string{"Drums"}}, {"Bass", []string{"Bass"}}, {"Vocals", []string{"Vocals"}}, {"Other", nil}}},
	{"Vocal + music", []part{{"Vocals", []string{"Vocals"}}, {"Music", nil}}},
	{"Drums only", []part{{"Drums", []string{"Drums"}}}},
	{"Bass only", []part{{"Bass", []string{"Bass"}}}},
	{"Vocals only", []part{{"Vocals", []string{"Vocals"}}}},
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

func estimate(seconds float64) time.Duration {
	return time.Duration((float64(chunks(int64(seconds*engineRate)))*chunkTime + 2) * float64(time.Second))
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

type made struct{ path, name string }

// separate runs the whole job and returns the files it made and the stems left out for being silent.
func separate(ctx context.Context, dir string, m model, sp split, src string, progress func(float64, string)) (files []made, silent []string, err error) {
	w, err := wavHeader(src)
	if err != nil {
		return nil, nil, err
	}
	if w.seconds() > maxSeconds {
		return nil, nil, fmt.Errorf("too long: the limit is %d minutes", maxSeconds/60)
	}
	if need := 900 + int(w.seconds()/60*450); memAvailableMB() < need {
		return nil, nil, fmt.Errorf("not enough free memory: %d MB needed", need)
	}
	work, err := os.MkdirTemp(dir, "work-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(work)
	progress(0, "Reading the sample")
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
	if err = runEngine(ctx, dir, m, in, filepath.Join(work, "out.wav"), chunks(int64(frames)), func(p float64) { progress(0.02+0.94*p, "Separating") }); err != nil {
		return nil, nil, err
	}
	progress(0.97, "Saving the stems")
	raw := make([]stem, len(m.Stems))
	for i := range raw {
		p := filepath.Join(work, fmt.Sprintf("out_stem_%d.wav", i))
		if raw[i].l, raw[i].r, err = readStereo(p); err != nil {
			return nil, nil, fmt.Errorf("the engine's output is missing: %w", err)
		}
		if len(raw[i].l) != frames {
			return nil, nil, errors.New("the engine's output has the wrong length")
		}
		os.Remove(p)
	}
	out := mix(sp, m.Stems, raw)
	// one gain for all of them, so they still add up to the original
	var top float32
	for _, o := range out {
		top = max(top, o.peak())
	}
	gain := float32(1)
	if top > 1 {
		gain = 1 / top
	}
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	folder, err := newFolder(filepath.Join(filepath.Dir(src), base+" Stems"))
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
		f := made{name: base + " " + sp.parts[i].name}
		f.path = filepath.Join(folder, f.name+".wav")
		if err = writeWav(f.path, o.l, o.r, false, gain); err != nil {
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

func newFolder(p string) (string, error) {
	for i := 1; i < 1000; i++ {
		q := p
		if i > 1 {
			q = fmt.Sprintf("%s %d", p, i)
		}
		err := os.Mkdir(q, 0755)
		if err == nil {
			return q, nil
		}
		if !os.IsExist(err) {
			return "", fmt.Errorf("can't write next to the sample: %w", err)
		}
	}
	return "", errors.New("too many stem folders for this sample")
}

func runEngine(ctx context.Context, dir string, m model, in, out string, n int, progress func(float64)) error {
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
			// the engine reports whole chunks; fill in between them from the usual time
			p := log.percent()
			guess := time.Since(start).Seconds() / (float64(n)*chunkTime + 1)
			progress(min(max(p, min(guess, p+0.95/float64(n))), 0.99))
		}
	}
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
