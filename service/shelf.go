package main

// The MODELS tab: what there is, what is on this MPC.

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

type shelf struct {
	models []model
	used   string // ids: the one that splits
	look   string // and the one whose details were opened
	open   bool
	more   bool // the whole catalogue is listed
	sure   bool // asking whether to remove it
	dlBusy bool
	dlText string // progress, or what went wrong
	dlProg float64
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

// looked is the model whose details are on show.
func (s *service) looked() model { return s.byID(s.look) }

// listed is the first choices and everything that is installed, or with "more" all of them, sorted.
func (s *service) listed() (l []model) {
	for _, m := range s.models {
		if s.more || m.Top || m.installed(s.modelDir()) || s.dlBusy && m.ID == s.look {
			l = append(l, m)
		}
	}
	state := func(m model) int {
		switch {
		case !m.installed(s.modelDir()):
			return 2
		case m.ID == s.used:
			return 0
		}
		return 1
	}
	slices.SortStableFunc(l, func(a, b model) int {
		by, c := s.ModelSort, 0
		switch max(by, -by) {
		case 2:
			c = cmp.Compare(a.Size, b.Size)
		case 3: // the most first
			c = cmp.Compare(len(b.names()), len(a.names()))
		case 4:
			x, _ := a.terms()
			y, _ := b.terms()
			c = cmp.Compare(x, y)
		case 5:
			c = cmp.Compare(state(a), state(b))
		}
		name := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		if by == -1 {
			return -name
		}
		if by < 0 {
			c = -c
		}
		return cmp.Or(c, name)
	})
	return
}

func (s *service) lookAt(id string) {
	if s.byID(id).ID != id {
		return
	}
	if id != s.look {
		s.dlText = ""
	}
	s.look, s.open, s.sure = id, true, false
}

func (s *service) useModel(m model) {
	if !m.installed(s.modelDir()) {
		return
	}
	if m.ID != s.used {
		s.used = m.ID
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
		s.sure = what == "remove"
		return
	}
	if !s.sure {
		return
	}
	s.sure = false
	for _, p := range []string{m.path(s.modelDir()), m.path(s.modelDir()) + ".part", m.path(s.modelDir()) + ".new"} {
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
	}
	if s.phase != "work" {
		s.settle()
	}
}

func (s *service) loadModels() {
	s.loadSettings()
	b, _ := os.ReadFile(filepath.Join(s.modelDir(), "in-use"))
	s.used = string(b)
	s.used = s.model().ID // nothing chosen yet, or something that is no longer listed: the default
	s.pickInstalled()
	s.look = s.used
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

// button is what the list says about a model, what a touch there does, and how it looks: 1 selected, 2 and 3 buttons, 4 busy.
func (s *service) button(m model) (text, does string, look int) {
	_, err := os.Stat(m.path(s.modelDir()) + ".part")
	switch {
	case m.installed(s.modelDir()) && m.ID == s.used:
		return "Selected", "", 1
	case m.installed(s.modelDir()):
		return "Select", "use " + m.ID, 2
	case s.dlBusy && m.ID == s.look:
		return fmt.Sprintf("%.0f%%", s.dlProg*100), "", 4
	case s.dlText != "" && m.ID == s.look:
		return "Try again", "get " + m.ID, 3
	case err == nil:
		return "Resume", "get " + m.ID, 3
	}
	return "Get", "get " + m.ID, 3
}

// terms puts a licence into words: short for the list, and what to watch out for.
func (m model) terms() (short, note string) {
	switch {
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
	if s.open {
		view, act = "detail", s.action(m)
	}
	put("mview", view)
	text := s.dlText
	if text == "" {
		text = map[string]string{"sure": "Remove this model?", "part": "Download not finished"}[act]
	}
	put("dltext", text)
	put("dlprogress", fmt.Sprintf("%.3f", s.dlProg))
	put("act", act)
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

	l := s.listed()
	for _, m := range l {
		size, stems := "", ""
		if m.Size > 0 {
			size, stems = mb(m.Size), fmt.Sprint(len(m.names()))
		}
		short, _ := m.terms()
		state, does, look := s.button(m)
		row(o, "model", state == "Selected", "open "+m.ID, m.Name, size, stems, short, state, does, fmt.Sprint(look))
	}
	if s.more {
		row(o, "model", false, "more", "Show fewer")
	} else if n := len(s.models) - len(l); n > 0 {
		row(o, "model", false, "more", fmt.Sprintf("View %d more", n))
	}

	put("umodel", s.model().Name)
	names, off := s.model().shown(), s.off()
	if len(s.model().wanted(off)) == len(names) {
		off = nil
	}
	for i := 0; i < maxStems; i++ {
		name, on := "", "0"
		if i < len(names) {
			name = names[i]
			if !off[name] {
				on = "1"
			}
		}
		put(fmt.Sprintf("opt%d", i+1), name)
		put(fmt.Sprintf("opt%d_on", i+1), on)
		put(fmt.Sprintf("opt%d_icon", i+1), fmt.Sprint(iconOf(name)))
	}
}
