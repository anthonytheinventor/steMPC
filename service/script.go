package main

// The link to the controller script (../script/stempc.lua), the only way into the project's sample pool.

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var errNoScript = errors.New("restart MPC once, then press ADD TO POOL")

const noJob = "0;end"

// ask leaves a job for the controller script and waits for its answer. The script can't read spaces or line breaks from
// a file, so paths and names travel as hex.
func (s *service) ask(ctx context.Context, what string, files []made, wait time.Duration) (int, string, error) {
	s.asking.Lock()
	defer s.asking.Unlock()
	s.jobs++
	id := fmt.Sprintf("%d-%d", time.Now().Unix(), s.jobs)
	job := id + ";" + what
	for _, f := range files {
		job += ";" + hex.EncodeToString([]byte(f.Path)) + ":" + hex.EncodeToString([]byte(f.Name))
	}
	file := filepath.Join(s.script, "pool-job")
	if err := writeAtomic(file, job+";end"); err != nil {
		return 0, "", err
	}
	defer writeAtomic(file, noJob)
	for end := time.Now().Add(wait); time.Now().Before(end); {
		select {
		case <-ctx.Done():
			return 0, "", ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
		b, _ := os.ReadFile(filepath.Join(s.script, "pool-answer"))
		if f := strings.Split(strings.TrimSpace(string(b)), ";"); len(f) == 4 && f[0] == id && f[3] == "end" {
			n, err := strconv.Atoi(f[1])
			return n, f[2], err
		}
	}
	return 0, "", errNoScript
}

func (s *service) setLink(ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	link := -1
	if ok {
		link = 1
	}
	if link != s.link {
		s.link = link
		if s.cancel == nil && s.phase == "ready" {
			s.settle()
		}
		s.publish()
	}
}

// checkLink finds out, while the plugin is open and nothing runs, whether MPC has loaded the controller script, so the
// screen can say so before a split rather than after it.
func (s *service) checkLink() {
	s.mu.Lock()
	want := s.link != 1 && s.cancel == nil && time.Since(s.seen) < 10*time.Second
	s.mu.Unlock()
	if want {
		_, _, err := s.ask(context.Background(), "ping", nil, 2*time.Second)
		s.setLink(err == nil)
	}
}

type poolSample struct {
	name string
	meta map[string]string
}

// path is the sample's file, when MPC tells it: the one value that names an existing file.
func (p poolSample) path() string {
	for _, v := range p.meta {
		if strings.HasPrefix(v, "/") {
			if st, err := os.Stat(v); err == nil && st.Mode().IsRegular() {
				return v
			}
		}
	}
	return ""
}

func unhex(v string) string {
	b, _ := hex.DecodeString(v)
	return string(b)
}

// parsePool reads the script's list: "<name>,<key>=<value>,...|<name>,..." with everything in hex.
func parsePool(v string) (l []poolSample) {
	for _, one := range strings.Split(v, "|") {
		f := strings.Split(one, ",")
		if f[0] == "" || f[0] == "-" {
			continue
		}
		p := poolSample{unhex(f[0]), map[string]string{}}
		for _, kv := range f[1:] {
			if k, v, ok := strings.Cut(kv, "="); ok {
				p.meta[unhex(k)] = unhex(v)
			}
		}
		l = append(l, p)
	}
	return
}

var scriptFiles = []string{"stempc.lua", "stempc.ini"}

// removeScript takes our own files out of MPC's Devices folder, after the plugin was uninstalled.
func (s *service) removeScript() {
	for _, f := range append([]string{"pool-job", "pool-answer"}, scriptFiles...) {
		os.Remove(filepath.Join(s.script, f))
	}
	os.Remove(s.script) // only when empty
}

type exeState int

const (
	exeSame exeState = iota
	exeReplaced
	exeGone
)

// exeNow tells whether the plugin was updated or uninstalled under the running service. A missing folder counts as gone
// only while the folder above it is there: a drive that was pulled out is not an uninstall.
func exeNow(exe string, was os.FileInfo) exeState {
	now, err := os.Stat(exe)
	switch {
	case err == nil && now.Size() == was.Size() && now.ModTime().Equal(was.ModTime()):
		return exeSame
	case err == nil:
		return exeReplaced
	}
	if _, err := os.Stat(filepath.Dir(exe)); err == nil {
		return exeSame // half way through an update
	}
	if _, err := os.Stat(filepath.Dir(filepath.Dir(exe))); err != nil {
		return exeSame
	}
	return exeGone
}

// installScript puts the controller script into MPC's Devices folder. MPC loads it the next time it starts.
func (s *service) installScript() error {
	for _, root := range []string{"/nvme", "/storage", "/data/UserData", "/sdcard"} {
		if _, err := os.Stat(root); err == nil && s.script == "" {
			s.script = filepath.Join(root, "MPC Documents", "Devices", "steMPC")
		}
	}
	if err := os.MkdirAll(s.script, 0755); err != nil {
		return err
	}
	for _, f := range scriptFiles {
		b, err := os.ReadFile(filepath.Join(s.dir, "script", f))
		if err != nil {
			return err
		}
		if have, _ := os.ReadFile(filepath.Join(s.script, f)); string(have) != string(b) {
			if err := writeAtomic(filepath.Join(s.script, f), string(b)); err != nil {
				return err
			}
		}
	}
	return writeAtomic(filepath.Join(s.script, "pool-job"), noJob)
}
