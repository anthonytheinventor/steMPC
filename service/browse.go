package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type entry struct {
	name string
	dir  bool
}

const rows = 8

// browser is the sample picker: "" is the list of drives.
type browser struct {
	path   string
	list   []entry
	top    int
	drives func() []string
}

func drives() (d []string) {
	if _, err := os.Stat("/nvme"); err == nil {
		d = append(d, "/nvme")
	}
	m, _ := os.ReadDir("/media")
	for _, e := range m {
		p := filepath.Join("/media", e.Name())
		if sub, err := os.ReadDir(p); err == nil && len(sub) > 0 {
			d = append(d, p)
		}
	}
	return
}

func driveName(p string) string {
	if p == "/nvme" {
		return "Internal"
	}
	return filepath.Base(p)
}

func (b *browser) open(path string) {
	b.top, b.list = 0, nil
	if path != "" {
		es, err := os.ReadDir(path)
		if err != nil {
			path = ""
		}
		for _, e := range es {
			n := e.Name()
			if strings.HasPrefix(n, ".") || n == "System Volume Information" {
				continue
			}
			if e.IsDir() {
				b.list = append(b.list, entry{n, true})
			} else if x := strings.ToLower(filepath.Ext(n)); x == ".wav" || x == ".wave" {
				b.list = append(b.list, entry{n, false})
			}
		}
		sort.SliceStable(b.list, func(i, j int) bool {
			x, y := b.list[i], b.list[j]
			if x.dir != y.dir {
				return x.dir
			}
			return natLess(strings.ToLower(x.name), strings.ToLower(y.name))
		})
	}
	b.path = path
	if path == "" {
		for _, d := range b.drives() {
			b.list = append(b.list, entry{d, true})
		}
	}
}

func (b *browser) up() {
	if b.path == "" {
		return
	}
	from := b.path
	for _, d := range b.drives() {
		if d == b.path {
			b.open("")
			return
		}
	}
	b.open(filepath.Dir(b.path))
	for i, e := range b.list { // stay where we came from
		if e.name == filepath.Base(from) {
			b.top = i / rows * rows
		}
	}
}

func (b *browser) page(n int) {
	if t := b.top + n*rows; t >= 0 && t < len(b.list) {
		b.top = t
	}
}

// pick opens a folder, or returns the sample in that row.
func (b *browser) pick(row int) string {
	i := b.top + row
	if row < 0 || row >= rows || i >= len(b.list) {
		return ""
	}
	e := b.list[i]
	p := e.name
	if b.path != "" {
		p = filepath.Join(b.path, e.name)
	}
	if e.dir {
		b.open(p)
		return ""
	}
	return p
}

func (b *browser) row(i int) string {
	i += b.top
	if i >= len(b.list) {
		return ""
	}
	e := b.list[i]
	switch {
	case b.path == "":
		return driveName(e.name) + "  >"
	case e.dir:
		return e.name + "  >"
	case b.path != "-":
		return strings.TrimSuffix(e.name, filepath.Ext(e.name))
	}
	return e.name
}

func (b *browser) title() string {
	if b.path == "" {
		return "Drives"
	}
	for _, d := range b.drives() {
		if r, ok := strings.CutPrefix(b.path+"/", d+"/"); ok {
			return strings.TrimSuffix(driveName(d)+"/"+r, "/")
		}
	}
	return b.path
}

// natLess sorts "take 2" before "take 10".
func natLess(a, b string) bool {
	dig := func(c byte) bool { return c >= '0' && c <= '9' }
	for a != "" && b != "" {
		if dig(a[0]) && dig(b[0]) {
			i, j := 0, 0
			for i < len(a) && dig(a[i]) {
				i++
			}
			for j < len(b) && dig(b[j]) {
				j++
			}
			x, y := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(x) != len(y) {
				return len(x) < len(y)
			}
			if x != y {
				return x < y
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func (b *browser) reload() {
	t := b.top
	b.open(b.path)
	if t < len(b.list) {
		b.top = t
	}
}
