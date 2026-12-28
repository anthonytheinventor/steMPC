package main

// The MODELS tab: what there is, what is on this MPC, and models from the user's own links.

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type shelf struct {
	models   []model // the catalogue, then the user's own
	used     string  // ids: the one that splits
	look     string  // and the one whose details were opened
	open     bool
	more     bool // the whole catalogue is listed
	sure     bool // asking whether to remove it
	dlBusy   bool
	dlText   string // progress, or what went wrong
	dlProg   float64
	checking string // the link being looked up
}

// modelDir is the one folder an update of the plugin keeps, so what the user chose is there too.
func (s *service) modelDir() string { return filepath.Join(s.dir, "models") }

func (s *service) byID(id string) model {
	for _, m := range s.models {
		if m.ID == id {
			return m
		}
	}
	return s.models[0]
}

func (s *service) model() model { return s.byID(s.used) }

// looked is the model whose details are on show; an empty one for how to add your own.
func (s *service) looked() model {
	if s.look == addOwn {
		return model{ID: addOwn}
	}
	return s.byID(s.look)
}

// listed starts with the first choices and everything that is installed or the user's own. The rest comes with showMore.
func (s *service) listed() (l []model) {
	short := func(m model) bool { return m.Link != "" || m.installed(s.modelDir()) }
	for _, want := range []func(model) bool{
		func(m model) bool { return m.Top },
		func(m model) bool { return !m.Top && short(m) },
		func(m model) bool { return s.more && !m.Top && !short(m) },
	} {
		for _, m := range s.models {
			if want(m) {
				l = append(l, m)
			}
		}
	}
	return
}

func (s *service) showMore() {
	if s.more = !s.more; s.more {
		s.readLinks()
	}
}

func (s *service) lookAt(id string) {
	if id == addOwn {
		s.readLinks()
	} else if s.byID(id).ID != id {
		return
	}
	s.look, s.open, s.sure, s.dlText = id, true, false, ""
	if m := s.looked(); m.Link != "" && m.Size == 0 && s.checking == "" {
		s.checking = m.Link
		go s.check(m)
	}
}

func (s *service) useModel(m model) {
	if !m.installed(s.modelDir()) {
		return
	}
	if m.ID != s.used {
		s.used, s.split = m.ID, 0
	}
	writeAtomic(filepath.Join(s.modelDir(), "in-use"), s.used)
	if s.phase == "model" {
		s.settle()
	}
}

// discard removes the model on show, in two presses. A download that was broken off goes too.
func (s *service) discard(what string) {
	m := s.looked()
	if what != "delete" {
		s.sure = what == "remove" && m.ID != addOwn
		return
	}
	if !s.sure {
		return
	}
	s.sure = false
	for _, p := range []string{m.path(s.modelDir()), m.path(s.modelDir()) + ".part"} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			s.dlText = err.Error()
			return
		}
	}
	if m.ID == s.used {
		s.pickInstalled()
	}
}

// pickInstalled falls back to a model that is there when the one in use isn't.
func (s *service) pickInstalled() {
	if !s.model().installed(s.modelDir()) {
		for _, m := range s.models {
			if m.installed(s.modelDir()) {
				s.used = m.ID
				break
			}
		}
		s.split = 0
	}
	if s.phase != "work" {
		s.settle()
	}
}

func (s *service) loadModels() {
	var own []model
	b, _ := os.ReadFile(filepath.Join(s.modelDir(), "own.json"))
	if json.Unmarshal(b, &own) == nil {
		for _, m := range own {
			if m.ID != "" && m.Link != "" && m.installed(s.modelDir()) {
				s.models = append(s.models[:len(s.models):len(s.models)], m)
			}
		}
	}
	b, _ = os.ReadFile(filepath.Join(s.modelDir(), "in-use"))
	s.used = string(b)
	s.used = s.model().ID // nothing chosen yet, or something that is no longer listed: the default
	s.pickInstalled()
	s.look = s.used
}

const addOwn = "add" // stands for a model where the row that explains it was opened

const ownFile = "My models.txt"

const ownHelp = `# steMPC: your own models. One Hugging Face link per line, to a BS-RoFormer or Mel-Band RoFormer
# file for BSRoformer.cpp that ends in .gguf. Pick the FP16 or BF16 version.
#
# You can name what the model gives, in its own order. One name more than it has stems names what is left over:
# https://huggingface.co/someone/some-repo/blob/main/vocals-FP16.gguf = Vocals, Music
`

func (s *service) ownPath() string {
	for _, d := range s.drives() {
		return filepath.Join(d, "Samples", "steMPC", ownFile)
	}
	return ""
}

var linkForm = regexp.MustCompile(`^https://huggingface\.co/([\w.-]+/[\w.-]+)/(?:blob|resolve)/([\w.-]+)/([^?#]+\.gguf)(?:\?.*)?$`)

func parseLink(line string) (m model, ok bool) {
	link, names, _ := strings.Cut(line, "=")
	if i := strings.Index(line, ".gguf?"); i >= 0 { // ?download=true
		link, names, _ = strings.Cut(line[:i+5]+strings.TrimPrefix(line[i+5:], "?download=true"), "=")
	}
	f := linkForm.FindStringSubmatch(strings.TrimSpace(link))
	if f == nil {
		return m, false
	}
	file, err := url.PathUnescape(f[3])
	if err != nil {
		return m, false
	}
	m = model{Repo: f[1], Rev: f[2], File: file, Link: strings.TrimSpace(line), By: strings.Split(f[1], "/")[0], Licence: "see its page"}
	m.Name = strings.TrimSuffix(path.Base(file), ".gguf")
	m.ID = "link " + m.Link // until it is looked up
	for _, n := range strings.Split(names, ",") {
		if n = strings.TrimSpace(strings.Map(func(r rune) rune {
			if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
				return -1
			}
			return r
		}, n)); n != "" {
			m.Stems = append(m.Stems, n)
		}
	}
	return m, true
}

// readLinks puts the user's list on the shelf. What is known about a link is kept; one that left the list stays for as long
// as its model is installed. The list file is made when there is none, with how to use it.
func (s *service) readLinks() {
	var keep, own []model
	known := map[string]model{}
	for _, m := range s.models {
		if m.Link == "" {
			keep = append(keep, m)
		} else {
			known[m.Link] = m
		}
	}
	p := s.ownPath()
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) && p != "" {
		if err = os.MkdirAll(filepath.Dir(p), 0755); err == nil {
			err = os.WriteFile(p, []byte(ownHelp), 0644)
		}
	}
	if err != nil {
		log.Print("own models: ", err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if m, ok := parseLink(strings.TrimSpace(l)); ok && len(own) < 100 {
			if k, ok := known[m.Link]; ok {
				m = k
				delete(known, m.Link)
			}
			own = append(own, m)
		}
	}
	for _, m := range known {
		if m.installed(s.modelDir()) {
			own = append(own, m)
		}
	}
	seen := map[string]bool{}
	for _, m := range own {
		if !seen[m.ID] {
			seen[m.ID] = true
			keep = append(keep, m)
		}
	}
	s.models = keep
}

// check looks a link up: the file's size and checksum, and whether the engine can run it.
func (s *service) check(m model) {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	got, err := m.lookUp(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checking = ""
	for i := range s.models {
		if s.models[i].ID != m.ID || err != nil {
			continue
		}
		s.models[i] = got
		if s.look == m.ID {
			s.look = got.ID
		}
		var own []model
		for _, o := range s.models {
			if o.Link != "" && o.Size > 0 {
				own = append(own, o)
			}
		}
		b, _ := json.Marshal(own)
		os.MkdirAll(s.modelDir(), 0755)
		writeAtomic(filepath.Join(s.modelDir(), "own.json"), string(b))
	}
	if err != nil && s.look == m.ID {
		s.dlText = err.Error()
	}
	s.publish()
}

func (m model) lookUp(ctx context.Context) (model, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", m.url(), nil)
	if err != nil {
		return m, err
	}
	req.Header.Set("User-Agent", "stempc")
	first := http.Header{} // Hugging Face describes the file in its first answer, which sends on to where the file is
	c := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.Response != nil && first.Get("X-Linked-Etag") == "" {
			first = r.Response.Header
		}
		if len(via) > 5 || r.URL.Scheme != "https" && via[0].URL.Scheme == "https" {
			return errors.New("the link leads somewhere else")
		}
		return nil
	}}
	res, err := c.Do(req)
	if err != nil {
		return m, errors.New("can't reach Hugging Face")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == 401 || res.StatusCode == 403:
		return m, errors.New("this model needs a Hugging Face account, or isn't there")
	case res.StatusCode != 200:
		return m, fmt.Errorf("Hugging Face answered %s", res.Status)
	}
	if first.Get("X-Linked-Etag") == "" {
		first = res.Header
	}
	m.SHA256 = strings.Trim(first.Get("X-Linked-Etag"), `"`)
	if b, err := hex.DecodeString(m.SHA256); err != nil || len(b) != 32 {
		return m, errors.New("Hugging Face gives no checksum for this file")
	}
	if rev := first.Get("X-Repo-Commit"); rev != "" {
		m.Rev = rev
	}
	info, err := readGGUF(res.Body)
	if err != nil {
		return m, err
	}
	m.Size = res.ContentLength
	if m.Size <= 0 {
		return m, errors.New("Hugging Face gives no size for this file")
	}
	switch n := len(m.Stems); {
	case n == info.stems+1:
		m.Stems, m.Rest = m.Stems[:n-1], m.Stems[n-1]
	case n == info.stems:
	case n > 0:
		return m, fmt.Errorf("this model has %d stems, but the list names %d", info.stems, n)
	case info.stems == 1:
		m.Stems, m.Rest = []string{"Stem"}, "Rest"
	default:
		for i := 1; i <= info.stems; i++ {
			m.Stems = append(m.Stems, fmt.Sprintf("Stem %d", i))
		}
	}
	m.About = strings.Join(m.names(), ", ")
	m.ID = "own-" + m.SHA256[:16]
	return m, nil
}

func mb(n int64) string {
	if n >= 1e9 {
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	}
	return fmt.Sprintf("%d MB", (n+5e5)/1e6)
}

// disk tells how many models there are, how much room they take, broken-off downloads included, and how much is left.
func (s *service) disk() (n int, used, free int64) {
	l, _ := os.ReadDir(s.modelDir())
	for _, e := range l {
		if st, err := e.Info(); err == nil && st.Mode().IsRegular() {
			used += st.Size()
			if strings.HasSuffix(e.Name(), ".gguf") {
				n++
			}
		}
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(s.dir, &fs) == nil {
		free = int64(fs.Bavail) * int64(fs.Bsize)
	}
	return
}

// action is what the details page offers for a model.
func (s *service) action(m model) string {
	have := m.installed(s.modelDir())
	_, err := os.Stat(m.path(s.modelDir()) + ".part")
	switch {
	case m.Size == 0:
		return "unknown"
	case s.dlBusy:
		return "busy"
	case s.sure:
		return "sure"
	case have && m.ID == s.used:
		return "used"
	case have:
		return "installed"
	case err == nil:
		return "part"
	}
	return "none"
}

// terms puts a licence into words: short for the list, and what to watch out for.
func (m model) terms() (short, note string) {
	switch {
	case m.Link != "":
		return "See its page", "Check its page before you release music made with it"
	case strings.HasPrefix(m.Licence, "non-commercial"):
		return "Non-commercial", "Not for music you sell"
	case m.Licence == "none stated":
		return "None stated", "Ask the author before you release music made with it"
	}
	return m.Licence, "An open license"
}

func (s *service) putModels(put func(k, v string), o *strings.Builder) {
	n, used, free := s.disk()
	inUse := "None"
	if s.model().installed(s.modelDir()) {
		inUse = s.model().Name
	}
	put("suse", inUse)
	put("scount", fmt.Sprint(n))
	put("sused", mb(used))
	put("sfree", mb(free))

	m, act := s.looked(), "hidden"
	view := "list"
	if s.open && m.ID == addOwn {
		view = "help"
	} else if s.open {
		view, act = "detail", s.action(m)
	}
	put("mview", view)
	text := s.dlText
	if text == "" {
		text = map[string]string{"sure": "Remove this model?", "part": "Download not finished"}[act]
	}
	if m.Link != "" && s.checking == m.Link {
		text = "Looking it up"
	}
	put("dltext", text)
	put("dlprogress", fmt.Sprintf("%.3f", s.dlProg))
	put("act", act)
	if m.ID == addOwn {
		put("dfile", strings.TrimPrefix(strings.TrimPrefix(s.ownPath(), "/nvme"), "/"))
	} else {
		short, note := m.terms()
		put("dname", m.Name)
		put("dabout", m.About)
		put("dstems", strings.Join(m.names(), ", "))
		if m.Size > 0 {
			put("dsize", mb(m.Size))
		}
		put("dlicence", short)
		put("dnote", note)
		by := m.By
		if by == "" {
			by = "Unknown"
		}
		put("dby", by)
		put("dlink", "huggingface.co/"+m.Repo)
	}

	l := s.listed()
	for _, m := range l {
		size, stems := "", ""
		if m.Size > 0 {
			size, stems = mb(m.Size), fmt.Sprint(len(m.names()))
		}
		short, _ := m.terms()
		state := ""
		switch {
		case !m.installed(s.modelDir()):
		case m.ID == s.used:
			state = "Selected"
		default:
			state = "Installed"
		}
		row(o, "model", state == "Selected", "open "+m.ID, m.Name, size, stems, short, state)
	}
	if s.more {
		row(o, "model", false, "open "+addOwn, "Add your own model")
		row(o, "model", false, "more", "Show fewer")
	} else {
		row(o, "model", false, "more", fmt.Sprintf("View %d more", len(s.models)-len(l)))
	}

	put("umodel", s.model().Name)
	sp := s.model().splits()
	for i := 0; i < maxSplits; i++ {
		name, on := "", "0"
		if i < len(sp) {
			name = sp[i].name
			if i == s.split {
				on = "1"
			}
		}
		put(fmt.Sprintf("opt%d", i+1), name)
		put(fmt.Sprintf("opt%d_on", i+1), on)
	}
}
