package main

// The 32-bit MPCs (Gen1: One, One+, Live, Live II, X, Key and Force). They have an engine of their own (engine-gen1/), which
// answers the same command line as bs_roformer-cli but runs only the models below, with 8-bit weights.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var gen1 = runtime.GOARCH == "arm"

// eightBit has the models that engine runs: how large each is once its weights are 8-bit, the memory a split takes, and how
// much of the sample it hears at a time, if not the usual 4 s. Karaoke was made for 11 s; with 8 it comes closer to that than with 4.
var eightBit = map[string]struct {
	size  int64
	mb    int
	chunk int
}{"sw6": {179451520, 90, 0}, "kim": {233150912, 140, 0}, "kar-gabox": {233150912, 250, 2 * chunk}}

// lineup is the models this MPC can run. The 8-bit ones are models of their own, with their own file, name and record of stems: a card
// or a folder of stems that moves to a Gen2 MPC must not pass them off as the full ones.
func lineup(all []model, dir string) (l []model) {
	if !gen1 {
		return all
	}
	for _, m := range all {
		if m.Eight = eightBit[m.ID].size; m.Eight > 0 {
			m.ID, m.Name, m.Local = m.ID+"-8bit", m.Name+" 8-bit", ""
			m.engine = filepath.Join(dir, "bs_roformer-cli")
			m.chunk = eightBit[strings.TrimSuffix(m.ID, "-8bit")].chunk
			l = append(l, m)
		}
	}
	return
}

// toEight turns the downloaded F16 file into the smaller one the Gen1 engine reads, and removes the download.
func (m model) toEight(ctx context.Context, from, to string) error {
	made := to + ".new"
	c := exec.CommandContext(ctx, m.engine, "-make", from, made)
	log := &tail{}
	c.Stdout, c.Stderr = log, log
	err := c.Run()
	if ctx.Err() != nil {
		os.Remove(made)
		return ctx.Err()
	}
	if err != nil {
		os.Remove(made)
		return fmt.Errorf("the model couldn't be converted: %v: %s", err, log.last())
	}
	if err := os.Rename(made, to); err != nil {
		return err
	}
	return os.Remove(from)
}

// forModels leaves out what isn't a drive of the user's: a Gen1 MPC has its own partitions in /media too.
func forModels(drives []string) (l []string) {
	for _, d := range drives {
		if n := filepath.Base(d); !gen1 || !strings.HasPrefix(n, "az01-") && !strings.HasPrefix(n, "acvs-") {
			l = append(l, d)
		}
	}
	return
}

// needMB is the free memory a split needs.
func needMB(m model, seconds float64) int {
	if gen1 { // the engine stops when less than 200 MB are free
		return 260 + eightBit[strings.TrimSuffix(m.ID, "-8bit")].mb + int(seconds/60*90)
	}
	return 550 + int(m.Size/1e6) + int(seconds/60*450)
}

// usualChunk is how long a chunk takes with 6 stems, until this run has shown it.
var usualChunk = func() time.Duration {
	if gen1 {
		return 38500 * time.Millisecond // on an MPC One+
	}
	return 7 * time.Second // on an MPC Live III
}()

// progressEvery is how often a split tells the screen how far it is. Drawing the page takes processor time, and on a Gen1 MPC the
// engine uses all four cores.
var progressEvery = func() time.Duration {
	if gen1 {
		return time.Second
	}
	return 250 * time.Millisecond
}()
