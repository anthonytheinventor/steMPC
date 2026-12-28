package main

// What was split before: a sample's stems share a folder, with a record of the audio they came from and the model.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const recordFile = ".stempc.json"

type madeStem struct {
	Model, Stem string
	File        string // "" when it was silent
}

// batch is the folder of one sample's stems. n is 2 or more when another sample of that name has the first one.
type batch struct {
	dir, base string
	n         int
	Source    string // the audio's checksum
	Made      []madeStem
}

// name is a stem's name in the pool, and its file's.
func (b *batch) name(m model, stem string) string {
	n := fmt.Sprintf("%s %s (%s)", b.base, stem, fileName(m.Name))
	if b.n > 1 {
		n += fmt.Sprintf(" %d", b.n)
	}
	return n
}

func (b *batch) file(m model, stem string) string {
	return filepath.Join(b.dir, b.name(m, stem)+".wav")
}

// has finds a stem that was made before: its file, or that it was silent.
func (b *batch) has(m model, stem string) (path string, silent, ok bool) {
	for _, x := range b.Made {
		if x.Model != m.ID || x.Stem != stem {
			continue
		}
		if x.File == "" {
			return "", true, true
		}
		p := filepath.Join(b.dir, x.File)
		if _, err := wavHeader(p); err == nil {
			return p, false, true
		}
	}
	return
}

func (b *batch) add(m model, stem, file string) {
	b.Made = slices.DeleteFunc(b.Made, func(x madeStem) bool { return x.Model == m.ID && x.Stem == stem })
	b.Made = append(b.Made, madeStem{m.ID, stem, file})
}

func (b *batch) save() error {
	j, _ := json.MarshalIndent(b, "", "\t")
	return writeAtomic(filepath.Join(b.dir, recordFile), string(j))
}

// openBatch finds the folder with this audio's stems, or a place for them. It makes nothing yet. Files of another sample of
// the same name, which projects may use, are left alone.
func openBatch(in, base, source string, m model) (*batch, error) {
	base = fileName(base)
	for i := 1; i < 1000; i++ {
		b := &batch{dir: filepath.Join(in, base), base: base, n: i}
		if i > 1 {
			b.dir += fmt.Sprintf(" %d", i)
		}
		j, err := os.ReadFile(filepath.Join(b.dir, recordFile))
		if err == nil {
			if json.Unmarshal(j, b) == nil && b.Source == source {
				return b, nil
			}
			continue
		}
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("can't read the stems' folder: %w", err)
		}
		// no record: a new folder, or one from an older version, which had other names
		if !slices.ContainsFunc(m.names(), func(n string) bool { _, err := os.Stat(b.file(m, n)); return err == nil }) {
			b.Source = source
			return b, nil
		}
	}
	return nil, errors.New("too many samples of this name")
}

// audioSHA is the checksum of a WAV's audio. MPC may write a sample's file anew with other chunks around it.
func audioSHA(path string) (string, error) {
	w, err := wavHeader(path)
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	fmt.Fprintln(h, w.format, w.bits, w.channels, w.rate)
	_, err = io.Copy(h, io.NewSectionReader(f, w.dataOff, w.frames*int64(w.channels*w.bits/8)))
	return hex.EncodeToString(h.Sum(nil)), err
}

// doSplit gets the picked sample's stems into the pool. Only what this model hasn't made of it before is split.
func (s *service) doSplit(ctx context.Context) error {
	s.mu.Lock()
	src, name, want, m := s.sample, s.name, s.model().wanted(s.off()), s.model()
	s.mu.Unlock()
	sum, err := audioSHA(src)
	if err != nil {
		return err
	}
	b, err := openBatch(stemsFolder(src, s.drives()), name, sum, m)
	if err != nil {
		return err
	}
	var missing []string
	for _, n := range want {
		if _, _, ok := b.has(m, n); !ok {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		n, _, err := s.ask(ctx, "stop", nil, 4*time.Second)
		if err == nil && n == 0 {
			return errors.New("stop playback first")
		} // no answer: go on, the stems are still saved
		s.setLink(err == nil)
		if err := s.split(ctx, b, m, missing, src); err != nil {
			return err
		}
	}
	var files []made
	var silent []string
	found := 0
	s.mu.Lock()
	for _, n := range want {
		p, quiet, ok := b.has(m, n)
		switch {
		case quiet:
			silent = append(silent, n)
		case ok:
			found++
			f := made{p, b.name(m, n)}
			if !slices.ContainsFunc(s.pool, func(p poolSample) bool { return p.name == f.Name && p.is(f.Path) }) {
				files = append(files, f)
			}
		}
	}
	s.mu.Unlock()
	if found == 0 {
		return errors.New("nothing found: every stem asked for is silent")
	}
	var notes []string
	if len(missing) == 0 {
		notes = append(notes, "Made before with "+m.Name)
	}
	if len(silent) > 0 {
		notes = append(notes, "Nothing heard in: "+strings.Join(silent, ", "))
	}
	note := strings.Join(notes, ". ")
	s.mu.Lock()
	s.stems, s.pending = files, len(files) > 0
	s.keepStems()
	if len(files) == 0 {
		delete(s.folded, s.name) // so they are seen
		s.focus = b.name(m, want[0])
		s.phase, s.status, s.detail, s.prog = "done", "Already in the pool", note, 1
	}
	s.mu.Unlock()
	if len(files) > 0 {
		s.finish(ctx, note)
	}
	return nil
}

// split makes the stems that are missing and writes them down.
func (s *service) split(ctx context.Context, b *batch, m model, missing []string, src string) error {
	s.mu.Lock()
	file := m.path(s.home(m))
	s.mu.Unlock()
	_, err := os.Stat(b.dir)
	fresh := os.IsNotExist(err)
	files, silent, err := separate(ctx, s.dir, file, m, missing, src, b, func(p float64, left time.Duration, what string) {
		detail := ""
		if left > 0 {
			detail = human(left) + " left"
		}
		s.show("work", fmt.Sprintf("%s  %d%%", what, int(p*100)), detail, p)
	})
	if err == nil && len(files)+len(b.Made) > 0 {
		for n, f := range files {
			b.add(m, n, filepath.Base(f))
		}
		for _, n := range silent {
			b.add(m, n, "")
		}
		err = b.save()
	}
	if err != nil {
		for _, f := range files {
			os.Remove(f)
		}
	}
	if fresh && (err != nil || len(files) == 0) {
		os.Remove(b.dir) // only if it is empty
	}
	return err
}
