package main

// The link to the controller script (../script/stempc.lua), the only way into the project's sample pool.

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var errNoScript = errors.New("restart MPC once, then press ADD TO POOL")

// a job is a line of Lua: loadfile is the only way MPC leaves scripts to read a file
func jobFile(text string) string { return "return \"" + text + "\"\n" }

var noJob = jobFile("0;end")

// heard takes a line the script printed: "stempc: answer <id>;<n>;<note>;end", or before that "stempc: part <id>;<text>".
func (s *service) heard(line string) {
	kind, rest, _ := strings.Cut(strings.TrimPrefix(line, "stempc: "), " ")
	f := strings.Split(strings.TrimSpace(rest), ";")
	s.ear.Lock()
	defer s.ear.Unlock()
	switch {
	case kind == "part" && len(f) == 2 && f[0] == s.job:
		s.parts = append(s.parts, f[1])
	case kind == "answer" && len(f) == 4 && f[0] == s.job && f[3] == "end":
		if n, err := strconv.Atoi(f[1]); err == nil && s.answer != nil {
			s.answer <- n
			s.answer = nil
		}
	}
}

// listen follows MPC's output in the system log, for heard.
func (s *service) listen() {
	for {
		c := exec.Command("journalctl", "-f", "-n", "0", "-o", "cat", "-u", "acvs", "-u", "inmusic-mpc")
		c.SysProcAttr = childOf()
		out, err := c.StdoutPipe()
		if err == nil {
			err = c.Start()
		}
		if err == nil {
			l := bufio.NewScanner(out)
			l.Buffer(nil, 1<<20)
			for l.Scan() {
				if strings.HasPrefix(l.Text(), "stempc: ") {
					s.heard(l.Text())
				}
			}
			c.Process.Kill()
			err = c.Wait()
		}
		log.Print("reading MPC's log: ", err)
		time.Sleep(5 * time.Second)
	}
}

// ask leaves a job for the controller script and waits for its answer: a number and, for "list", text.
func (s *service) ask(ctx context.Context, what string, files []made, wait time.Duration) (int, string, error) {
	s.asking.Lock()
	defer s.asking.Unlock()
	s.jobs++
	id := fmt.Sprintf("%d-%d", time.Now().Unix(), s.jobs)
	job := id + ";" + what
	for _, f := range files {
		job += ";" + hex.EncodeToString([]byte(f.Path)) + ":" + hex.EncodeToString([]byte(f.Name))
	}
	answer := make(chan int, 1)
	s.ear.Lock()
	s.job, s.answer, s.parts = id, answer, nil
	s.ear.Unlock()
	file := filepath.Join(s.script, "pool-job")
	if err := writeAtomic(file, jobFile(job+";end")); err != nil {
		return 0, "", err
	}
	defer writeAtomic(file, noJob)
	select {
	case <-ctx.Done():
		return 0, "", ctx.Err()
	case n := <-answer:
		s.ear.Lock()
		defer s.ear.Unlock()
		return n, strings.Join(s.parts, "|"), nil
	case <-time.After(wait):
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

// poolSample is a sample in the project. MPC tells its name and length, not where its file is; findFiles looks for that.
type poolSample struct {
	name   string
	frames int64
	path   string
}

// parsePool reads the script's list: "<name in hex>,<frames>|...".
func parsePool(v string) (l []poolSample) {
	for _, one := range strings.Split(v, "|") {
		name, n, _ := strings.Cut(one, ",")
		if b, err := hex.DecodeString(name); err == nil && len(b) > 0 {
			frames, _ := strconv.ParseInt(n, 10, 64)
			l = append(l, poolSample{name: string(b), frames: frames})
		}
	}
	return
}

// is tells whether a file holds this sample: the right length, which MPC may count at its own sample rate.
func (p poolSample) is(path string) bool {
	w, err := wavHeader(path)
	if err != nil || p.frames == 0 {
		return false
	}
	return w.frames == p.frames || (w.frames*engineRate/int64(w.rate)-p.frames+2)/5 == 0
}

const driveTime = 15 * time.Second // a drive full of samples takes minutes to go through

// findFiles looks for the samples' files by name and length: first in the given places, then on every drive. It stops
// when all are found.
func findFiles(l []poolSample, places, drives []string) {
	want := map[string][]int{}
	left := 0
	for i, p := range l {
		if p.path == "" && p.frames > 0 {
			k := strings.ToLower(p.name)
			want[k] = append(want[k], i)
			left++
		}
	}
	try := func(path string) {
		x := filepath.Ext(path)
		if e := strings.ToLower(x); e != ".wav" && e != ".wave" {
			return
		}
		for _, i := range want[strings.ToLower(strings.TrimSuffix(filepath.Base(path), x))] {
			if l[i].path == "" && l[i].is(path) {
				l[i].path = path
				left--
			}
		}
	}
	for _, d := range places {
		es, _ := os.ReadDir(d)
		for _, e := range es {
			if !e.IsDir() && left > 0 {
				try(filepath.Join(d, e.Name()))
			}
		}
	}
	for _, d := range drives {
		end := time.Now().Add(driveTime)
		filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
			switch {
			case left == 0 || time.Now().After(end):
				return filepath.SkipAll
			case err != nil:
				return nil
			case e.IsDir() && p != d && strings.HasPrefix(e.Name(), "."):
				return filepath.SkipDir
			case !e.IsDir():
				try(p)
			}
			return nil
		})
	}
}

var scriptFiles = []string{"stempc.lua", "stempc.ini"}

// removeScript takes our own files out of MPC's Devices folder, after the plugin was uninstalled.
func (s *service) removeScript() {
	for _, f := range append([]string{"pool-job"}, scriptFiles...) {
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
