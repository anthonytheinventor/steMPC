package main

import (
	"bytes"
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	if b.row(0) != "zz  >" || b.row(1) != "take 2.WAV" || b.row(2) != "take 10.wav" || b.row(3) != "" {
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
			if f := strings.Split(string(b), ";"); len(f) == 5 && f[1] == "add" && f[2] == "2f61206220632e776176:612062" {
				os.WriteFile(filepath.Join(s.script, "pool-answer"), []byte(f[0]+";2;ok;end"), 0644)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	if n, err := s.toPool(context.Background(), []made{{"/a b c.wav", "a b"}, {"/d.wav", "d"}}); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if b, _ := os.ReadFile(job); string(b) != noJob {
		t.Fatalf("job left behind: %s", b)
	}
	if _, err := s.ask(context.Background(), "stop", nil, 300*time.Millisecond); err == nil {
		t.Fatal("no answer should be an error")
	}
}
