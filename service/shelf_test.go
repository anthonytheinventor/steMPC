package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testGGUF is a model file with one weight of n two-byte numbers (all 1.0) and an array to step over.
func testGGUF(arch string, stems, kind uint32, n int) []byte {
	var b bytes.Buffer
	num := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	str := func(s string) { num(uint64(len(s))); b.WriteString(s) }
	b.WriteString("GGUF")
	num(uint32(3))
	num(uint64(1))
	num(uint64(4))
	str("general.architecture")
	num(uint32(8))
	str(arch)
	str(arch + ".freqs")
	num(uint32(9))
	num(uint32(4))
	num(uint64(3))
	num([3]uint32{2, 2, 2})
	str(arch + ".dim")
	num(uint32(4))
	num(uint32(256))
	str(arch + ".num_stems")
	num(uint32(4))
	num(stems)
	str("w")
	num(uint32(1))
	num(uint64(n))
	num(kind)
	num(uint64(0))
	for b.Len()%32 != 0 {
		b.WriteByte(0)
	}
	one := uint16(0x3c00)
	if kind == ggmlBF16 {
		one = 0x3f80
	}
	for i := 0; i < n; i++ {
		num(one)
	}
	return b.Bytes()
}

func TestToF16(t *testing.T) {
	p := filepath.Join(t.TempDir(), "m")
	os.WriteFile(p, testGGUF("mel_band_roformer", 2, ggmlBF16, 700001), 0644)
	if err := toF16(p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, testGGUF("mel_band_roformer", 2, ggmlF16, 700001)) {
		t.Fatal("not the same as an F16 file")
	}
	for name, b := range map[string][]byte{"quantized": testGGUF("bs_roformer", 1, 8, 10), "other": testGGUF("llama", 1, 1, 10), "cut": testGGUF("bs_roformer", 1, 1, 10)[:90], "page": []byte("<!doctype html>")} {
		if _, err := readGGUF(bytes.NewReader(b)); err == nil {
			t.Error(name, "should be refused")
		}
	}
}

func TestCatalogue(t *testing.T) {
	top, ids := 0, map[string]bool{}
	for _, m := range models {
		if m.ID == "" || ids[m.ID] || m.Name == "" || m.About == "" || m.Licence == "" || m.Size == 0 || len(m.SHA256) != 64 || len(m.Rev) != 40 {
			t.Error("incomplete", m)
		}
		ids[m.ID] = true
		if m.Top {
			top++
		}
		if n := len(m.shown()); n < 2 || n > maxStems {
			t.Error(m.ID, n)
		}
		if strings.ContainsAny(m.url(), " |") {
			t.Error(m.url())
		}
	}
	if top != 4 {
		t.Error(top, "listed first")
	}
}

func waitFor(t *testing.T, s *service, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 500; i++ {
		s.mu.Lock()
		done := ok()
		s.mu.Unlock()
		if done {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("waited for ", what, ": ", s.last)
}

// said is for when s.mu is held, says for when it isn't.
func (s *service) said(line string) bool { return strings.Contains("\n"+s.last, "\n"+line+"\n") }

func (s *service) says(line string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.said(line)
}

// A second model: downloaded and converted, used for a split with what is left over, removed.
func TestSecondModel(t *testing.T) {
	s, _ := newTestService(t)
	body := testGGUF("mel_band_roformer", 1, ggmlBF16, 5000)
	src := filepath.Join(t.TempDir(), "src")
	os.WriteFile(src, body, 0644)
	sum, _ := fileSHA(src)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "m", time.Time{}, bytes.NewReader(body))
	}))
	defer srv.Close()
	s.models = append(s.models[:1:1], model{ID: "two", Name: "Two", URL: srv.URL, SHA256: sum, Size: int64(len(body)), Stems: []string{"Vocals"}, Rest: "Music", Licence: "MIT"})
	s.command("open two")
	if !s.says("act=none") || !s.says("dstems=Vocals, Music") {
		t.Fatal(s.last)
	}
	s.command("back")
	s.command("get two") // from the list; it doesn't take over from the one in use
	waitFor(t, s, "the download", func() bool { return strings.Contains(s.last, "\tSelect\tuse two\t2\n") && s.cancel == nil })
	s.command("use two")
	s.command("open two")
	if !s.says("act=used") {
		t.Fatal(s.last)
	}
	if !s.says("opt1=Vocals") || !s.says("opt2=Music") || !s.says("opt3=") || !strings.Contains(s.last, "\tTwo\t0 MB\t2\tMIT\tSelected\t\t1\n") {
		t.Fatal(s.last)
	}
	// as after a restart
	again := &service{dir: s.dir, run: s.run, shelf: shelf{models: s.models}}
	again.loadModels()
	if again.model().ID != "two" || again.phase != "ready" {
		t.Fatal(again.model(), again.phase)
	}
	// a stand-in engine that gives half the input as its only stem
	os.WriteFile(filepath.Join(s.dir, "bs_roformer-cli"), []byte("#!/bin/sh\ncp \"$2\" \"$3\"\n"), 0755)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go scriptStandIn(ctx, s)
	s.command("row 1")
	s.command("start")
	s.waitPhase(t, "done")
	s.mu.Lock()
	status, detail := s.status, s.detail
	s.mu.Unlock()
	if status != "1 stem added to the pool" || detail != "Nothing heard in: Music" {
		t.Fatal(status, detail) // the engine took all of it, so nothing is left over
	}
	s.command("delete") // not asked for yet
	if !s.says("act=used") {
		t.Fatal(s.last)
	}
	s.command("remove")
	if !s.says("act=sure") {
		t.Fatal(s.last)
	}
	s.command("keep")
	s.command("remove")
	s.command("delete")
	if !s.says("act=none") || s.model().ID != "sw6" || !s.says("opt6=Other") {
		t.Fatal(s.last)
	}
	if l, _ := filepath.Glob(filepath.Join(s.modelDir(), "*.gguf*")); len(l) != 1 {
		t.Fatal(l)
	}
	s.command("open sw6")
	s.command("remove")
	s.command("delete")
	if s.phase != "model" || !s.says("act=none") {
		t.Fatal(s.phase, s.last)
	}
}

func TestModelList(t *testing.T) {
	s, _ := newTestService(t)
	s.used, s.look = "", "" // the first start
	s.loadModels()
	s.publish()
	if s.used != "sw6" || !s.says("suse=BS-RoFormer SW") || !s.says("scount=1") || !s.says("mview=list") || !s.says("act=hidden") {
		t.Fatal(s.last)
	}
	s.models[0].Top = true
	s.models = append(s.models[:1:1], models[1:]...)
	count := func() int { return strings.Count("\n"+s.last, "\nmodel=") }
	s.publish()
	if count() != 5 || !strings.Contains(s.last, "\nmodel=1\topen sw6\tBS-RoFormer SW\t") || !s.says("model=0\tmore\tView 58 more") {
		t.Fatal(count(), s.last)
	}
	other := models[20] // an installed one joins the first four
	os.WriteFile(other.path(s.modelDir()), nil, 0644)
	os.Truncate(other.path(s.modelDir()), other.Size)
	s.publish()
	if count() != 6 || !strings.Contains(s.last, "\topen "+other.ID+"\t") || !strings.Contains(s.last, "\tSelect\tuse "+other.ID+"\t2\n") || !s.says("scount=2") {
		t.Fatal(count(), s.last)
	}
	s.command("more")
	if count() != len(models)+1 || !s.says("model=0\tmore\tShow fewer") {
		t.Fatal(count(), s.last)
	}
	s.command("open " + other.ID)
	if !s.says("mview=detail") || !s.says("act=installed") || !s.says("dname="+other.Name) {
		t.Fatal(s.last)
	}
	s.command("use")
	if s.used != other.ID || !s.says("act=used") {
		t.Fatal(s.used, s.last)
	}
	s.command("open nonsense")
	s.command("open " + models[2].ID)
	s.command("use") // not installed
	if s.used != other.ID || !s.says("act=none") {
		t.Fatal(s.used, s.last)
	}
	s.command("back")
	s.command("more")
	if !s.says("mview=list") || !s.says("act=hidden") || count() != 6 {
		t.Fatal(s.last)
	}
}
