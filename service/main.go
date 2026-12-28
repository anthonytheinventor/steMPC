// stemmerd: the Superior SteMPC's background service. It downloads the model, runs the separation engine and hands the
// finished stems to the controller script, which adds them to the project's sample pool. The plugin is only its screen:
// it reads /run/superior-stempc/state and sends short commands to /run/superior-stempc/cmd.sock.
package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var version = "dev"

const (
	idleExit = 10 * time.Minute
)

type service struct {
	mu       sync.Mutex
	dir, run string
	script   string // the controller script's folder in MPC's Devices folder
	m        model
	b        browser
	phase    string // model, download, ready, work, done, error
	status   string
	detail   string
	prog     float64
	sample   string
	info     wavInfo
	split    int
	cancel   context.CancelFunc
	seen     time.Time
	last     string
	jobs     int
	asking   sync.Mutex // one job for the script at a time
	link     int        // is the controller script there: 0 not known yet, 1 yes, -1 no
}

const linkHelp = "For the pool: allow Unverified Controller Scripts, restart MPC"

func (s *service) settle() { // the phase when nothing is going on
	s.prog, s.detail = 0, ""
	if s.link < 0 {
		s.detail = linkHelp
	}
	if !s.m.installed(filepath.Join(s.dir, "models")) {
		s.phase, s.status = "model", fmt.Sprintf("Download the model first (%d MB)", s.m.Size/1000000)
		return
	}
	s.phase, s.status = "ready", "Pick a sample"
	if s.sample != "" {
		s.status = "Ready: about " + human(estimate(s.info.seconds()))
	}
}

func human(d time.Duration) string {
	if d < 100*time.Second {
		return fmt.Sprintf("%d s", int(d.Seconds()+.5))
	}
	return fmt.Sprintf("%.1f min", d.Minutes())
}

func clean(v string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 {
			return ' '
		}
		return r
	}, v)
}

func (s *service) publish() {
	var o strings.Builder
	put := func(k, v string) { fmt.Fprintf(&o, "%s=%s\n", k, clean(v)) }
	put("phase", s.phase)
	put("status", s.status)
	put("detail", s.detail)
	put("progress", fmt.Sprintf("%.3f", s.prog))
	put("split", strconv.Itoa(s.split))
	put("path", s.b.title())
	put("page", fmt.Sprintf("%d / %d", s.b.top/rows+1, max(1, (len(s.b.list)+rows-1)/rows)))
	name, about := "No sample picked", ""
	if s.sample != "" {
		name = filepath.Base(s.sample)
		about = fmt.Sprintf("%.1f s, %g kHz, %s", s.info.seconds(), float64(s.info.rate)/1000, map[bool]string{true: "mono", false: "stereo"}[s.info.channels == 1])
	}
	put("sample", name)
	put("about", about)
	for i := 0; i < rows; i++ {
		put(fmt.Sprintf("row%d", i+1), s.b.row(i))
		j := s.b.top + i
		on := "0"
		if j < len(s.b.list) && s.sample != "" && filepath.Join(s.b.path, s.b.list[j].name) == s.sample {
			on = "1"
		}
		put(fmt.Sprintf("row%d_on", i+1), on)
	}
	if o.String() == s.last {
		return
	}
	s.last = o.String()
	if err := writeAtomic(filepath.Join(s.run, "state"), s.last); err != nil {
		log.Print(err)
	}
}

func writeAtomic(p, v string) error {
	if err := os.WriteFile(p+".new", []byte(v), 0644); err != nil {
		return err
	}
	return os.Rename(p+".new", p)
}

func (s *service) command(c string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.publish()
	s.seen = time.Now()
	f := strings.Fields(c)
	if len(f) == 0 {
		return
	}
	n := 0
	if len(f) > 1 {
		n, _ = strconv.Atoi(f[1])
	}
	busy := s.cancel != nil
	switch f[0] {
	case "hello":
	case "cancel":
		if busy {
			s.cancel()
			s.status = "Cancelling"
		}
	case "row", "up", "page", "split", "download", "start":
		if busy {
			return
		}
		switch f[0] {
		case "row":
			if p := s.b.pick(n - 1); p != "" {
				w, err := wavHeader(p)
				if err != nil {
					s.phase, s.status, s.detail = "error", "Can't use this sample", err.Error()
					return
				}
				s.sample, s.info = p, w
				s.settle()
			}
			writeAtomic(filepath.Join(s.dir, "last-folder"), s.b.path)
		case "up":
			s.b.up()
		case "page":
			s.b.page(n)
		case "split":
			if n >= 0 && n < len(splits) {
				s.split = n
			}
		case "download":
			if s.phase != "work" {
				s.background(s.doDownload)
			}
		case "start":
			switch {
			case !s.m.installed(filepath.Join(s.dir, "models")):
				s.settle()
			case s.sample == "":
				s.status = "Pick a sample first"
			default:
				s.background(s.doSplit)
			}
		}
	}
}

// background runs a job; s.mu is held by the caller.
func (s *service) background(job func(context.Context) error) {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.prog, s.detail = 0, ""
	go func() {
		err := job(ctx)
		stopped := ctx.Err() != nil
		cancel()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.cancel, s.seen = nil, time.Now()
		switch {
		case stopped:
			s.settle()
			s.detail = "Cancelled"
		case err != nil:
			log.Print(err)
			s.phase, s.status, s.detail, s.prog = "error", "That didn't work", err.Error(), 0
		}
		s.publish()
	}()
}

func (s *service) show(phase, status, detail string, p float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.phase, s.status, s.detail, s.prog = phase, status, detail, p
	s.publish()
}

func (s *service) doDownload(ctx context.Context) error {
	var shown time.Time
	s.show("download", "Downloading the model", "", 0)
	err := s.m.download(ctx, filepath.Join(s.dir, "models"), func(n int64) {
		if n == s.m.Size {
			s.show("download", "Checking the download", "", 1)
		} else if time.Since(shown) > 300*time.Millisecond {
			shown = time.Now()
			s.show("download", "Downloading the model", fmt.Sprintf("%d of %d MB", n/1000000, s.m.Size/1000000), float64(n)/float64(s.m.Size))
		}
	})
	if err == nil {
		s.mu.Lock()
		s.settle()
		s.mu.Unlock()
	}
	return err
}

func (s *service) doSplit(ctx context.Context) error {
	s.mu.Lock()
	src, sp, est := s.sample, splits[s.split], estimate(s.info.seconds())
	s.mu.Unlock()
	s.show("work", "Stopping playback", "", 0)
	n, err := s.ask(ctx, "stop", nil, 4*time.Second)
	if err == nil && n == 0 {
		return errors.New("stop playback first")
	} // no answer: go on, the stems are still saved
	s.setLink(err == nil)
	start := time.Now()
	files, silent, err := separate(ctx, s.dir, s.m, sp, src, func(p float64, what string) {
		left := est - time.Since(start)
		d := "Almost done"
		if left > 3*time.Second {
			d = "About " + human(left) + " left"
		}
		s.show("work", what, d, p)
	})
	if err != nil {
		return err
	}
	s.show("work", "Adding to the sample pool", "", 0.99)
	n, perr := s.toPool(ctx, files)
	if ctx.Err() != nil { // the stems are finished: keep them, say where
		perr, n = errors.New("cancelled"), 0
	}
	note := fmt.Sprintf("Done in %s", human(time.Since(start)))
	if len(silent) > 0 {
		note += ". Silent, left out: " + strings.Join(silent, ", ")
	}
	s.b.reload(&s.mu)
	if perr != nil {
		s.show("done", fmt.Sprintf("%d stems saved, not in the pool", len(files)), "Load them from the sample's Stems folder. "+perr.Error(), 1)
		return nil
	}
	s.show("done", fmt.Sprintf("%d stems added to the pool", n), note, 1)
	return nil
}

func (b *browser) reload(mu *sync.Mutex) {
	mu.Lock()
	defer mu.Unlock()
	t := b.top
	b.open(b.path)
	if t < len(b.list) {
		b.top = t
	}
}

func (s *service) toPool(ctx context.Context, files []made) (int, error) {
	n, err := s.ask(ctx, "add", files, 25*time.Second)
	if err == nil && n < len(files) {
		err = fmt.Errorf("MPC took %d of %d", n, len(files))
	}
	return n, err
}

const noJob = "0;end"

// ask leaves a job for the controller script and waits for its answer. The script can't read spaces or line breaks from
// a file, so paths and names travel as hex.
func (s *service) ask(ctx context.Context, what string, files []made, wait time.Duration) (int, error) {
	s.asking.Lock()
	defer s.asking.Unlock()
	s.jobs++
	id := fmt.Sprintf("%d-%d", time.Now().Unix(), s.jobs)
	job := id + ";" + what
	for _, f := range files {
		job += ";" + hex.EncodeToString([]byte(f.path)) + ":" + hex.EncodeToString([]byte(f.name))
	}
	file := filepath.Join(s.script, "pool-job")
	if err := writeAtomic(file, job+";end"); err != nil {
		return 0, err
	}
	defer writeAtomic(file, noJob)
	for end := time.Now().Add(wait); time.Now().Before(end); {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
		b, _ := os.ReadFile(filepath.Join(s.script, "pool-answer"))
		if f := strings.Split(strings.TrimSpace(string(b)), ";"); len(f) == 4 && f[0] == id && f[3] == "end" {
			return strconv.Atoi(f[1])
		}
	}
	return 0, errors.New("MPC's script didn't answer: turn on Unverified Controller Scripts and restart MPC")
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
		if s.cancel == nil && (s.phase == "ready" || s.phase == "model") {
			s.settle()
			s.publish()
		}
	}
}

// checkLink finds out, while the plugin is open and nothing runs, whether MPC has loaded the controller script, so the
// screen can say so before a split rather than after it.
func (s *service) checkLink() {
	s.mu.Lock()
	want := s.link != 1 && s.cancel == nil && time.Since(s.seen) < 10*time.Second
	s.mu.Unlock()
	if want {
		_, err := s.ask(context.Background(), "ping", nil, 2*time.Second)
		s.setLink(err == nil)
	}
}

var scriptFiles = []string{"superiorStempc.lua", "superiorStempc.ini"}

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
			s.script = filepath.Join(root, "MPC Documents", "Devices", "Superior SteMPC")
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

func main() {
	log.SetFlags(0)
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	was, err := os.Stat(exe)
	if err != nil {
		log.Fatal(err)
	}
	s := &service{dir: filepath.Dir(exe), run: "/run/superior-stempc", m: models[0], split: 0, seen: time.Now()}
	if v := os.Getenv("STEMMER_RUN"); v != "" {
		s.run = v
	}
	sock := filepath.Join(s.run, "cmd.sock")
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	if len(os.Args) > 1 { // stemmerd <command>: send it to the running service
		c, err := net.Dial("unixgram", sock)
		if err != nil {
			log.Fatal(err)
		}
		if _, err = c.Write([]byte(strings.Join(os.Args[1:], " "))); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll(s.run, 0755); err != nil {
		log.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(s.run, "lock"), os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		log.Fatal(err)
	}
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return // already running
	}
	old, _ := filepath.Glob(filepath.Join(s.dir, "work-*")) // left by a run that was cut off
	for _, d := range old {
		os.RemoveAll(d)
	}
	os.Remove(sock)
	conn, err := net.ListenPacket("unixgram", sock)
	if err != nil {
		log.Fatal(err)
	}
	s.script = os.Getenv("STEMMER_SCRIPT")
	if err := s.installScript(); err != nil {
		log.Print("controller script: ", err)
	}
	s.b.drives = drives
	last, _ := os.ReadFile(filepath.Join(s.dir, "last-folder"))
	s.b.open(string(last))
	s.settle()
	s.publish()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		t := time.NewTicker(5 * time.Second)
		gone := 0
		for {
			select {
			case <-quit:
			case <-t.C:
				s.mu.Lock()
				busy := s.cancel != nil
				idle := !busy && time.Since(s.seen) > idleExit
				s.mu.Unlock()
				switch exeNow(exe, was) {
				case exeReplaced: // the plugin starts the new one
					idle = !busy
				case exeGone:
					if gone++; gone >= 6 { // 30 s: not just an update swapping folders
						s.removeScript()
						idle = true
					}
				default:
					gone = 0
				}
				if !idle {
					s.checkLink()
					continue
				}
			}
			s.mu.Lock()
			if s.cancel != nil {
				s.cancel()
			}
			s.mu.Unlock()
			for i := 0; i < 20; i++ {
				time.Sleep(100 * time.Millisecond)
				s.mu.Lock()
				free := s.cancel == nil
				s.mu.Unlock()
				if free {
					break
				}
			}
			os.Remove(sock)
			os.Remove(filepath.Join(s.run, "state"))
			os.Exit(0)
		}
	}()
	b := make([]byte, 256)
	for {
		n, _, err := conn.ReadFrom(b)
		if err != nil {
			log.Fatal(err)
		}
		s.command(string(b[:n]))
	}
}
