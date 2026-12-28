package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func sine(n int, f, rate float64) []float32 {
	x := make([]float32, n)
	for i := range x {
		x[i] = float32(0.5 * math.Sin(2*math.Pi*f*float64(i)/rate))
	}
	return x
}

func TestWavRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.wav")
	x, y := sine(5000, 440, 44100), sine(5000, 999, 44100)
	for _, fl := range []bool{true, false} {
		if err := writeWav(p, x, y, fl, 1); err != nil {
			t.Fatal(err)
		}
		l, r, err := readStereo(p)
		if err != nil || len(l) != len(x) {
			t.Fatal(err, len(l))
		}
		for i := range l {
			if math.Abs(float64(l[i]-x[i])) > 3e-7 || math.Abs(float64(r[i]-y[i])) > 3e-7 {
				t.Fatal("sample", i, l[i], x[i])
			}
		}
	}
}

func TestBadWavs(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.wav")
	for _, b := range []string{"", "RIFF", "RIFF0000WAVE", "RIFF0000WAVEfmt \x04\x00\x00\x00abcd", "RIFF0000WAVEdata\x00\x00\x00\x00", "ID3 something else entirely"} {
		os.WriteFile(p, []byte(b), 0644)
		if _, err := wavHeader(p); err == nil {
			t.Errorf("%q was accepted", b)
		}
	}
}

func TestResample(t *testing.T) {
	for _, from := range []int{22050, 48000, 96000} {
		x := sine(from, 1000, float64(from))
		y, want := resample(x, from, 44100), sine(44100, 1000, 44100)
		var e, z float64
		for i := 2000; i < 42000; i++ {
			d := float64(y[i] - want[i])
			e += d * d
			z += float64(want[i]) * float64(want[i])
		}
		if snr := 10 * math.Log10(z/e); snr < 70 {
			t.Errorf("from %d: SNR %.0f dB", from, snr)
		}
	}
	var p float64 // 30 kHz must not fold back
	for _, v := range resample(sine(96000, 30000, 96000), 96000, 44100)[2000:40000] {
		p = math.Max(p, math.Abs(float64(v)))
	}
	if p > 0.001 {
		t.Error("aliasing", p)
	}
}

func TestMix(t *testing.T) {
	names := models[0].Stems
	in := make([]stem, 6)
	for i := range in {
		in[i] = stem{[]float32{float32(int(1) << i)}, []float32{0}}
	}
	want := map[string][]float32{"6 stems": {2, 1, 8, 16, 32, 4}, "4 stems": {2, 1, 8, 4 + 16 + 32}, "Vocal + music": {8, 55}, "Drums only": {2}, "Bass only": {1}, "Vocals only": {8}}
	for _, sp := range splits {
		out := mix(sp, names, in)
		for i, w := range want[sp.name] {
			if len(out) != len(want[sp.name]) || out[i].l[0] != w {
				t.Errorf("%s part %d: %v, want %v", sp.name, i, out[i].l, w)
			}
		}
	}
}

func TestChunks(t *testing.T) {
	for s, want := range map[float64]int{1: 1, 4: 1, 15: 4, 60: 17} {
		if n := chunks(int64(s * 44100)); n != want {
			t.Error(s, n, want)
		}
	}
}

func TestBrowser(t *testing.T) {
	d := t.TempDir()
	for _, n := range []string{"take 10.wav", "take 2.WAV", "notes.txt", ".hidden.wav"} {
		os.WriteFile(filepath.Join(d, n), nil, 0644)
	}
	os.Mkdir(filepath.Join(d, "zz"), 0755)
	b := browser{drives: func() []string { return []string{d} }}
	b.open("")
	b.pick(0)
	if b.row(0) != "zz  >" || b.row(1) != "take 2" || b.row(2) != "take 10" || b.row(3) != "" {
		t.Fatal(b.list)
	}
	if p := b.pick(1); p != filepath.Join(d, "take 2.WAV") {
		t.Fatal(p)
	}
	b.pick(0)
	b.up()
	b.up()
	if b.path != "" {
		t.Fatal(b.path)
	}
	b.up()
	b.open("/gone")
	if b.path != "" {
		t.Fatal("a missing folder should show the drives")
	}
}

func TestDownload(t *testing.T) {
	body := make([]byte, 700000)
	for i := range body {
		body[i] = byte(i * 7)
	}
	cut := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cut { // the first answer breaks off
			cut = false
			w.Header().Set("Content-Length", "700000")
			w.Write(body[:300000])
			return
		}
		http.ServeContent(w, r, "m", time.Time{}, bytes.NewReader(body))
	}))
	defer srv.Close()
	d := t.TempDir()
	src := filepath.Join(d, "src")
	os.WriteFile(src, body, 0644)
	sum, _ := fileSHA(src)
	m := model{File: "m.gguf", URL: srv.URL, SHA256: sum, Size: int64(len(body))}
	if err := m.download(context.Background(), d, func(int64) {}); err != nil || !m.installed(d) {
		t.Fatal(err)
	}
	if got, _ := fileSHA(m.path(d)); got != sum {
		t.Fatal("wrong content")
	}
	m.File, m.SHA256 = "bad.gguf", "00"
	if err := m.download(context.Background(), d, func(int64) {}); err == nil || m.installed(d) {
		t.Fatal("a wrong checksum was accepted")
	}
	if _, err := os.Stat(m.path(d) + ".part"); err == nil {
		t.Fatal("the bad part file was kept")
	}
}

func TestAsk(t *testing.T) {
	d := t.TempDir()
	s := &service{dir: "..", script: filepath.Join(d, "dev")}
	if err := s.installScript(); err != nil {
		t.Fatal(err)
	}
	job := filepath.Join(s.script, "pool-job")
	go func() { // a script that takes both
		for i := 0; i < 50; i++ {
			b, _ := os.ReadFile(job)
			if f := jobParts(b); len(f) == 5 && f[1] == "add" && f[2] == "2f61206220632e776176:612062" {
				s.heard("stempc: answer " + f[0] + ";2;ok;end")
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	if n, _, err := s.ask(context.Background(), "add", []made{{"/a b c.wav", "a b"}, {"/d.wav", "d"}}, 5*time.Second); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if b, _ := os.ReadFile(job); string(b) != noJob {
		t.Fatalf("job left behind: %s", b)
	}
	if _, _, err := s.ask(context.Background(), "stop", nil, 300*time.Millisecond); err == nil {
		t.Fatal("no answer should be an error")
	}
}

// newTestService has a stand-in engine that returns the input as every stem, and a one-byte model.
func newTestService(t *testing.T) (*service, string) {
	d := t.TempDir()
	music := filepath.Join(d, "music")
	for _, p := range []string{"models", "run", "dev", "music"} {
		if err := os.Mkdir(filepath.Join(d, p), 0755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(d, "bs_roformer-cli"), []byte("#!/bin/sh\n[ -e \"$(dirname \"$0\")/slow\" ] && exec sleep 30\nfor i in 0 1 2 3 4 5; do cp \"$2\" \"${3%.wav}_stem_$i.wav\"; done\n"), 0755)
	m := models[0]
	m.Size = 1
	os.WriteFile(m.path(filepath.Join(d, "models")), []byte("x"), 0644)
	x := sine(48000, 440, 48000)
	for i := range x {
		x[i] *= 0.4
	}
	if err := writeWav(filepath.Join(music, "My Beat.wav"), x, x, false, 1); err != nil {
		t.Fatal(err)
	}
	s := &service{dir: d, run: filepath.Join(d, "run"), script: filepath.Join(d, "dev"), models: []model{m}, source: srcFiles, seen: time.Now()}
	s.files.drives = func() []string { return []string{music} }
	s.files.open(music)
	s.settle()
	return s, music
}

func (s *service) waitPhase(t *testing.T, want string) {
	t.Helper()
	for i := 0; i < 600; i++ {
		s.mu.Lock()
		p, busy := s.phase, s.cancel != nil
		s.mu.Unlock()
		if p == want && (busy == (want == "work")) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("phase %s (%s, %s), want %s", s.phase, s.status, s.detail, want)
}

func jobParts(b []byte) []string {
	v := strings.TrimSuffix(strings.TrimPrefix(string(b), "return \""), "\"\n")
	return strings.Split(v, ";")
}

// scriptStandIn answers every job as MPC's script would.
func scriptStandIn(ctx context.Context, s *service) {
	last := ""
	for ctx.Err() == nil {
		b, _ := os.ReadFile(filepath.Join(s.script, "pool-job"))
		f := jobParts(b)
		if len(f) >= 3 && f[0] != last && f[len(f)-1] == "end" {
			last = f[0]
			s.heard("stempc: answer " + f[0] + ";" + strconv.Itoa(max(1, len(f)-3)) + ";ok;end")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWholeSplit(t *testing.T) {
	s, music := newTestService(t)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go scriptStandIn(ctx, s)
	s.command("row 1")
	s.command("split 1")
	s.command("start")
	s.waitPhase(t, "done")
	if s.status != "4 stems added to the pool" || s.link != 1 {
		t.Fatal(s.status, s.detail, s.link)
	}
	for _, n := range []string{"Drums", "Bass", "Vocals", "Other"} {
		w, err := wavHeader(filepath.Join(music, "My Beat Stems", "My Beat "+n+".wav"))
		if err != nil || w.bits != 24 || w.channels != 2 || w.rate != engineRate {
			t.Error(n, w, err)
		}
	}
	s.command("start") // again: a second folder, the first one stays
	s.waitPhase(t, "done")
	if _, err := os.Stat(filepath.Join(music, "My Beat Stems 2")); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(s.dir, "work-*")); len(left) != 0 {
		t.Fatal("left behind", left)
	}
}

func TestCancel(t *testing.T) {
	s, music := newTestService(t)
	os.WriteFile(filepath.Join(s.dir, "slow"), nil, 0644)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go scriptStandIn(ctx, s)
	s.command("start")
	if s.status != "Pick a sample first" {
		t.Fatal(s.status)
	}
	s.command("row 1")
	s.command("start")
	s.waitPhase(t, "work")
	time.Sleep(600 * time.Millisecond)
	s.command("row 1") // ignored while it works
	s.command("cancel")
	s.waitPhase(t, "ready")
	if left, _ := filepath.Glob(filepath.Join(s.dir, "work-*")); len(left) != 0 {
		t.Fatal("left behind", left)
	}
	if e, _ := os.ReadDir(music); len(e) != 1 {
		t.Fatal("a cancelled split left files", e)
	}
}

func TestLinkAndPending(t *testing.T) {
	s, music := newTestService(t)
	s.checkLink()
	if s.link != -1 || !strings.Contains(s.detail, "Restart MPC") {
		t.Fatal(s.detail)
	}
	// stems from a split made before MPC knew the script: kept, and added later with one press
	p := filepath.Join(music, "My Beat.wav")
	s.stems, s.pending = []made{{p, "My Beat Drums"}, {filepath.Join(music, "gone.wav"), "Gone"}}, true
	s.keepStems()
	s.stems, s.pending = nil, false
	s.loadStems()
	s.settle()
	if s.phase != "saved" || len(s.stems) != 1 {
		t.Fatal(s.phase, s.stems)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go scriptStandIn(ctx, s)
	s.command("pool")
	s.waitPhase(t, "done")
	if s.status != "1 stems added to the pool" || s.source != srcStems || s.link != 1 {
		t.Fatal(s.status, s.source, s.link)
	}
	s.loadStems()
	if s.pending {
		t.Fatal("still pending")
	}
}

func TestPoolList(t *testing.T) {
	s, music := newTestService(t)
	h := func(v string) string { return hex.EncodeToString([]byte(v)) }
	file := filepath.Join(music, "My Beat.wav")
	w, _ := wavHeader(file)
	os.Mkdir(filepath.Join(music, "x"), 0755) // the right name, the wrong length
	os.WriteFile(filepath.Join(music, "x", "Loop 10.wav"), []byte("no wav"), 0644)
	s.files.open("")
	go func() {
		for i := 0; i < 200; i++ {
			b, _ := os.ReadFile(filepath.Join(s.script, "pool-job"))
			if f := jobParts(b); len(f) == 3 && f[1] == "list" {
				s.heard("stempc: part other;" + h("Not ours") + ",5")
				s.heard("stempc: part " + f[0] + ";" + h("Loop 10") + ",4410")
				s.heard("stempc: part " + f[0] + ";" + h("my beat") + "," + strconv.FormatInt(w.frames, 10))
				s.heard("stempc: answer " + f[0] + ";2;list;end")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	s.source = srcPool
	s.readPool()
	if len(s.pool) != 2 || s.pool[1].name != "my beat" || s.other.row(0) != "Loop 10" {
		t.Fatal(s.pool, s.other.list)
	}
	s.command("row 2")
	if s.sample != file || s.name != "my beat" || s.phase != "ready" {
		t.Fatal(s.sample, s.name, s.phase, s.detail)
	}
	s.command("row 1") // no such file
	if s.phase != "error" || s.sample != file {
		t.Fatal(s.phase, s.sample)
	}
	if l := parsePool("-"); len(l) != 0 {
		t.Fatal(l)
	}
}

func TestPreview(t *testing.T) {
	s, _ := newTestService(t)
	s.command("play me")
	if s.preview != 0 {
		t.Fatal("nothing is picked")
	}
	s.command("row 1")
	s.command("play me")
	for i := 0; i < 200; i++ {
		s.mu.Lock()
		p := s.preview
		s.mu.Unlock()
		if p != 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	st, err := os.Stat(filepath.Join(s.run, "preview.raw"))
	if err != nil || s.preview != 1 || s.playTo != "me" || st.Size() < 44000*4 || st.Size()%4 != 0 {
		t.Fatal(err, s.preview, s.playTo)
	}
	s.command("stop")
	if s.preview != 0 {
		t.Fatal("still playing")
	}
}

func TestPace(t *testing.T) {
	p := &pace{n: 4}
	last := 0.0
	for ms := 0; ms <= 40000; ms += 250 { // 10 s a chunk
		at := time.Duration(ms) * time.Millisecond
		got, left := p.at(at, float64(ms/10000)/4)
		if got < last || got > 1 {
			t.Fatal("went back", ms, last, got)
		}
		last = got
		if ms < 10000 && left != 0 {
			t.Fatal("a time before anything was measured", left)
		}
		if want := 40*time.Second - at; ms >= 10000 && ms < 39000 && (left-want).Abs() > time.Second {
			t.Fatal(ms, left, want)
		}
	}
	if last != 1 {
		t.Fatal(last)
	}
}

func TestExeNow(t *testing.T) {
	d := filepath.Join(t.TempDir(), "plugins", "ours")
	exe := filepath.Join(d, "stemmerd")
	os.MkdirAll(d, 0755)
	os.WriteFile(exe, []byte("1"), 0755)
	was, _ := os.Stat(exe)
	check := func(want exeState, what string) {
		t.Helper()
		if got := exeNow(exe, was); got != want {
			t.Errorf("%s: %d, want %d", what, got, want)
		}
	}
	check(exeSame, "untouched")
	os.WriteFile(exe, []byte("22"), 0755)
	check(exeReplaced, "updated")
	os.Remove(exe)
	check(exeSame, "half way through an update")
	os.Remove(d)
	check(exeGone, "uninstalled")
	os.Remove(filepath.Dir(d))
	check(exeSame, "drive pulled out")
}

func TestRemoveScript(t *testing.T) {
	s := &service{dir: "..", script: filepath.Join(t.TempDir(), "dev")}
	if err := s.installScript(); err != nil {
		t.Fatal(err)
	}
	s.removeScript()
	if _, err := os.Stat(s.script); err == nil {
		t.Fatal("still there")
	}
}
