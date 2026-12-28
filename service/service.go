package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type service struct {
	mu        sync.Mutex
	dir, run  string
	script    string // the controller script's folder in MPC's Devices folder
	models    []model
	mi        int // the chosen model
	pool      []poolSample
	top       int    // the list's first row
	focus     string // turn to this sample's page when it shows up
	finding   int    // number of the last search for a file
	drives    func() []string
	stems     []made // of the last split; kept across restarts
	pending   bool   // they are not in the pool yet
	phase     string // model, ready, work, done, saved, error
	status    string
	detail    string
	prog      float64
	dl        string // none, busy, installed
	dlText    string
	dlProg    float64
	sample    string // the picked sample's file
	name      string // and its name in the pool
	info      wavInfo
	split     int
	cancel    context.CancelFunc
	preview   int // number of the last preview, for playTo; 0 = stopped
	previews  int
	playTo    string
	seen      time.Time
	last      string
	jobs      int
	asking    sync.Mutex // one job for the script at a time
	ear       sync.Mutex // for the next three: the job being asked, and what came back
	job       string
	answer    chan int
	parts     []string
	listening atomic.Bool
	link      int // is the controller script there: 0 not known yet, 1 yes, -1 no
}

func (s *service) model() model     { return s.models[s.mi] }
func (s *service) modelDir() string { return filepath.Join(s.dir, "models") }

// settle sets the phase for when nothing is going on.
func (s *service) settle() {
	s.prog, s.detail, s.dlProg, s.dlText = 0, "", 0, ""
	s.dl = "none"
	if !s.model().installed(s.modelDir()) {
		s.phase, s.status = "model", ""
		return
	}
	s.dl = "installed"
	if s.pending && len(s.stems) > 0 {
		s.phase, s.status = "saved", fmt.Sprintf("%d stems saved, not in the pool yet", len(s.stems))
		s.detail = "Press ADD TO POOL to add them to this project"
		if s.link < 0 {
			s.detail = "Restart MPC once, then press ADD TO POOL"
		}
		return
	}
	s.phase, s.status = "ready", "Pick a sample"
	if s.sample != "" {
		s.status = "Ready"
	}
	if s.link < 0 {
		s.detail = "Restart MPC once so stems can reach the pool"
	}
}

func (s *service) publish() {
	var o strings.Builder
	put := func(k, v string) { fmt.Fprintf(&o, "%s=%s\n", k, clean(v)) }
	put("phase", s.phase)
	put("status", s.status)
	put("detail", s.detail)
	put("progress", fmt.Sprintf("%.3f", s.prog))
	put("dl", s.dl)
	put("dltext", s.dlText)
	put("dlprogress", fmt.Sprintf("%.3f", s.dlProg))
	put("preview", strconv.Itoa(s.preview))
	put("playto", s.playTo)
	m := s.model()
	put("mname", m.Name)
	put("mabout", m.About)
	put("msize", fmt.Sprintf("%d MB download", m.Size/1000000))
	put("mlicence", "Licence: "+m.Licence)
	put("path", s.poolTitle())
	put("page", fmt.Sprintf("%d / %d", s.top/rows+1, max(1, (len(s.pool)+rows-1)/rows)))
	name, about := "Nothing picked", ""
	if s.sample != "" {
		name = s.name
		about = fmt.Sprintf("%.1f s, %g kHz, %s", s.info.seconds(), float64(s.info.rate)/1000, map[bool]string{true: "mono", false: "stereo"}[s.info.channels == 1])
	}
	put("sample", name)
	put("about", about)
	for i := 0; i < rows; i++ {
		row, on := "", "0"
		if j := s.top + i; j < len(s.pool) {
			row = s.pool[j].name
			if row == s.name {
				on = "1"
			}
		}
		put(fmt.Sprintf("row%d", i+1), row)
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

func (s *service) command(c string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.publish()
	s.seen = time.Now()
	f := strings.Fields(c)
	if len(f) == 0 {
		return
	}
	arg, n := "", 0
	if len(f) > 1 {
		arg = f[1]
		n, _ = strconv.Atoi(arg)
	}
	switch f[0] {
	case "page":
		s.page(n)
		return
	case "stop":
		s.preview = 0
		return
	case "cancel":
		if s.cancel != nil {
			s.cancel()
			s.status = "Cancelling"
		}
		return
	}
	if s.cancel != nil {
		return
	}
	switch f[0] {
	case "row":
		s.pick(n - 1)
	case "split":
		if n >= 0 && n < len(splits) {
			s.split = n
		}
	case "play":
		if s.sample == "" {
			s.status = "Pick a sample first"
			return
		}
		s.previews++
		go s.doPreview(s.sample, arg, s.previews)
	case "download":
		if !s.model().installed(s.modelDir()) {
			s.dl = "busy"
			s.background(s.doDownload)
		}
	case "pool":
		if len(s.stems) > 0 && s.phase != "model" {
			s.phase, s.status = "work", "Adding to the sample pool"
			s.background(func(ctx context.Context) error { s.finish(ctx, ""); return nil })
		}
	case "start":
		switch {
		case s.phase == "model":
		case s.sample == "":
			s.status = "Pick a sample first"
		default:
			s.phase, s.status, s.preview = "work", "Starting", 0
			s.background(s.doSplit)
		}
	}
}

const previewSeconds = 60

// doPreview decodes the start of a sample for the plugin that asked (there may be more than one) to play.
func (s *service) doPreview(path, to string, id int) {
	l, r, err := readStereoMax(path, previewSeconds)
	if err == nil {
		err = writeRaw(filepath.Join(s.run, "preview.raw"), l, r)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.phase, s.status, s.detail = "error", "Can't play this sample", err.Error()
	} else if id == s.previews && path == s.sample && s.phase != "work" {
		s.preview, s.playTo = id, to
	}
	s.publish()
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
		case stopped && s.phase != "saved":
			s.settle()
			if s.phase == "ready" {
				s.status = "Cancelled"
			}
		case err != nil && s.dl == "busy":
			log.Print(err)
			s.settle()
			s.dlText = err.Error()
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
	m := s.model()
	show := func(text string, p float64) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.dlText, s.dlProg = text, p
		s.publish()
	}
	var shown time.Time
	show("Connecting", 0)
	err := m.download(ctx, s.modelDir(), func(n int64) {
		if n == m.Size {
			show("Checking the download", 1)
		} else if time.Since(shown) > 300*time.Millisecond {
			shown = time.Now()
			show(fmt.Sprintf("%d of %d MB", n/1000000, m.Size/1000000), float64(n)/float64(m.Size))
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
	src, name, sp, m := s.sample, s.name, splits[s.split], s.model()
	taken := map[string]bool{}
	for _, p := range s.pool {
		taken[p.name] = true
	}
	s.mu.Unlock()
	n, _, err := s.ask(ctx, "stop", nil, 4*time.Second)
	if err == nil && n == 0 {
		return errors.New("stop playback first")
	} // no answer: go on, the stems are still saved
	s.setLink(err == nil)
	files, silent, err := separate(ctx, s.dir, m, sp, src, stemsFolder(src, s.drives()), name, taken, func(p float64, left time.Duration, what string) {
		detail := ""
		if left > 0 {
			detail = human(left) + " left"
		}
		s.show("work", fmt.Sprintf("%s  %d%%", what, int(p*100)), detail, p)
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.stems, s.pending = files, true
	s.keepStems()
	s.mu.Unlock()
	note := ""
	if len(silent) > 0 {
		note = "Nothing heard in: " + strings.Join(silent, ", ")
	}
	s.finish(ctx, note)
	return nil
}

// finish puts the last stems into the pool.
func (s *service) finish(ctx context.Context, note string) {
	s.show("work", "Adding to the sample pool", "", 0.99)
	s.mu.Lock()
	files := s.stems
	s.mu.Unlock()
	n, window, err := s.ask(ctx, "add", files, 25*time.Second)
	if err == nil {
		s.setLink(true)
	} else if errors.Is(err, errNoScript) {
		s.setLink(false)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil && n == len(files) {
		s.pending, s.focus = false, files[0].Name
		s.keepStems()
		go s.readPool()
		s.phase, s.status, s.detail, s.prog = "done", fmt.Sprintf("%d stems added to the pool", n), note, 1
	} else {
		s.settle()
		if err == nil {
			s.detail = fmt.Sprintf("MPC took %d of %d. Press ADD TO POOL to try again.", n, len(files))
			if b, _ := hex.DecodeString(window); len(b) > 0 {
				s.detail = fmt.Sprintf("Close MPC's %s window, then press ADD TO POOL", b)
			}
		}
	}
	s.publish()
}

type keptStems struct {
	Pending bool
	Stems   []made
}

func (s *service) keepStems() {
	b, _ := json.Marshal(keptStems{s.pending, s.stems})
	writeAtomic(filepath.Join(s.dir, "last-stems"), string(b))
}

func (s *service) loadStems() {
	var k keptStems
	b, _ := os.ReadFile(filepath.Join(s.dir, "last-stems"))
	if json.Unmarshal(b, &k) != nil {
		return
	}
	for _, f := range k.Stems {
		if _, err := os.Stat(f.Path); err == nil {
			s.stems = append(s.stems, f)
		}
	}
	s.pending = k.Pending && len(s.stems) > 0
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

func writeAtomic(p, v string) error {
	if err := os.WriteFile(p+".new", []byte(v), 0644); err != nil {
		return err
	}
	return os.Rename(p+".new", p)
}
