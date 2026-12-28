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
		sp := m.splits()
		if len(sp) < 3 || len(sp) > maxSplits || len(m.names()) < 2 {
			t.Error(m.ID, sp)
		}
		if strings.ContainsAny(m.url(), " |") {
			t.Error(m.url())
		}
	}
	if top != 4 {
		t.Error(top, "listed first")
	}
}

func TestParseLink(t *testing.T) {
	for line, want := range map[string]string{
		"https://huggingface.co/a/b.c/blob/main/x/y%20z-FP16.gguf":                      "a/b.c main x/y z-FP16.gguf ",
		"https://huggingface.co/a/b/resolve/main/x.gguf?download=true = Vocals, Mu/sic": "a/b main x.gguf Vocals|Music",
		"https://huggingface.co/a/b/resolve/main/x.gguf = Lead":                         "a/b main x.gguf Lead",
		"http://huggingface.co/a/b/resolve/main/x.gguf":                                 "",
		"https://huggingface.co.evil.com/a/b/resolve/main/x.gguf":                       "",
		"https://huggingface.co/a/b":                                                    "",
		"https://huggingface.co/a/b/resolve/main/x.ckpt":                                "",
		"# https://huggingface.co/a/b/resolve/main/x.gguf":                              "",
	} {
		got := ""
		if m, ok := parseLink(line); ok {
			got = m.Repo + " " + m.Rev + " " + m.File + " " + strings.Join(m.Stems, "|")
		}
		if got != want {
			t.Errorf("%s: %q", line, got)
		}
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

func (s *service) says(line string) bool { return strings.Contains("\n"+s.last, "\n"+line+"\n") }

// The user's own link: looked up, downloaded and converted, used for a split with what is left over, removed.
func TestOwnModel(t *testing.T) {
	s, music := newTestService(t)
	body := testGGUF("mel_band_roformer", 1, ggmlBF16, 5000)
	src := filepath.Join(t.TempDir(), "src")
	os.WriteFile(src, body, 0644)
	sum, _ := fileSHA(src)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hub" {
			w.Header().Set("X-Linked-Etag", `"`+sum+`"`)
			w.Header().Set("X-Repo-Commit", "abc")
			http.Redirect(w, r, "/file", 302)
			return
		}
		http.ServeContent(w, r, "m", time.Time{}, bytes.NewReader(body))
	}))
	defer srv.Close()
	s.command("open add")
	list := filepath.Join(music, "Samples", "steMPC", ownFile)
	if b, err := os.ReadFile(list); err != nil || string(b) != ownHelp || !s.says("mview=help") || !s.says("act=hidden") || !s.says("dfile="+list[1:]) {
		t.Fatal(err, s.last)
	}
	s.command("download") // nothing there: ignored
	link := "https://huggingface.co/a/b/resolve/main/x-BF16.gguf = Vocals, Music"
	os.WriteFile(list, []byte(ownHelp+"\r\n"+link+"\r\n"), 0644)
	s.mu.Lock()
	s.readLinks()
	s.models[1].URL = srv.URL + "/hub"
	s.mu.Unlock()
	s.command("open " + s.models[1].ID)
	waitFor(t, s, "the look-up", func() bool { return s.says("act=none") })
	if m := s.looked(); m.Rev != "abc" || m.Size != int64(len(body)) || m.Rest != "Music" || !s.says("dstems=Vocals, Music") {
		t.Fatal(m, s.last)
	}
	s.command("download")
	waitFor(t, s, "the download", func() bool { return s.says("act=used") && s.cancel == nil })
	if !s.says("opt1=Vocals + music") || !s.says("opt4=") || !strings.Contains(s.last, "\tx-BF16\t0 MB\t2\tSee its page\tSelected\n") {
		t.Fatal(s.last)
	}
	// as after a restart
	again := &service{dir: s.dir, run: s.run, shelf: shelf{models: s.models[:1]}}
	again.loadModels()
	if again.model().Name != "x-BF16" || again.phase != "ready" {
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
	if s.status != "1 stems added to the pool" || s.detail != "Nothing heard in: Music" {
		t.Fatal(s.status, s.detail) // the engine took all of it, so nothing is left over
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
	if !s.says("act=none") || s.model().ID != "sw6" || !s.says("opt2=4 stems") {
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
	if count() != 6 || !strings.Contains(s.last, "\topen "+other.ID+"\t") || !strings.Contains(s.last, "\tInstalled\n") || !s.says("scount=2") {
		t.Fatal(count(), s.last)
	}
	s.command("more")
	if count() != len(models)+2 || !s.says("model=0\topen add\tAdd your own model") || !s.says("model=0\tmore\tShow fewer") {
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

// With STEMMER_ONLINE set, looks up a real link on Hugging Face.
func TestLookUpReal(t *testing.T) {
	if os.Getenv("STEMMER_ONLINE") == "" {
		t.Skip()
	}
	m, _ := parseLink("https://huggingface.co/chenmozhijin/BSRoformer-GGUF/blob/main/anvuew/BS-RoFormer/BSRoformer-anvuew-FP16.gguf = Vocals, Music")
	got, err := m.lookUp(context.Background())
	if err != nil || got.SHA256 != models[1].SHA256 && got.SHA256 != "bb25b9fded9780ca19bbc86db17669fb975b142b5e280d850806959130bcd19f" || got.Size != 102430304 || got.Rest != "Music" {
		t.Fatal(got, err)
	}
	m, _ = parseLink("https://huggingface.co/chenmozhijin/BSRoformer-GGUF/blob/main/anvuew/BS-RoFormer/BSRoformer-anvuew-Q8_0.gguf")
	if _, err = m.lookUp(context.Background()); err == nil || !strings.Contains(err.Error(), "FP16") {
		t.Fatal(err)
	}
}
