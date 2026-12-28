package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type model struct {
	ID, Name, File, URL, SHA256 string
	Size                        int64
	Stems                       []string // the engine's output order
	About, Licence              string
}

// The first is the default. The SW weights have no stated licence: private use only until that changes.
var models = []model{{
	ID: "sw6", Name: "BS-RoFormer SW", File: "bs_roformer_sw_6stem-F16.gguf",
	URL:    "https://huggingface.co/studio409/BSRoformer-SW-6Stem-GGUF/resolve/main/bs_roformer_sw_6stem-F16.gguf",
	SHA256: "f4bb0d024db4cbb1d38c043652f7277d830e25babafcf013403ee7344641a82a", Size: 350443040,
	Stems: []string{"Bass", "Drums", "Other", "Vocals", "Guitar", "Piano"}, About: "6 stems: drums, bass, vocals, guitar, piano, other", Licence: "not stated by its publisher",
}}

func (m model) path(dir string) string { return filepath.Join(dir, m.File) }

// installed means the full size is there: the checksum was checked before the file got its name.
func (m model) installed(dir string) bool {
	st, err := os.Stat(m.path(dir))
	return err == nil && st.Size() == m.Size
}

func fileSHA(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), err
}

// download resumes a part file, checks the checksum, then puts the model in place.
func (m model) download(ctx context.Context, dir string, progress func(done int64)) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	part := m.path(dir) + ".part"
	var have int64
	if st, err := os.Stat(part); err == nil {
		have = st.Size()
	}
	if have > m.Size {
		os.Remove(part)
		have = 0
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) == nil && int64(fs.Bavail)*int64(fs.Bsize) < m.Size-have+(50<<20) {
		return fmt.Errorf("not enough space: %d MB needed", (m.Size-have)>>20)
	}
	for try := 0; have < m.Size; try++ {
		n, err := m.fetch(ctx, part, have, progress)
		if n > have {
			try = 0
		}
		have = n
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil && try >= 4 {
			return fmt.Errorf("download failed: %w", err)
		}
		if have < m.Size {
			select {
			case <-time.After(2 * time.Second):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	sum, err := fileSHA(part)
	if err != nil {
		return err
	}
	if sum != m.SHA256 {
		os.Remove(part)
		return errors.New("the downloaded model is not the expected file; it was deleted")
	}
	return os.Rename(part, m.path(dir))
}

func (m model) fetch(ctx context.Context, part string, have int64, progress func(int64)) (int64, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	stall := time.AfterFunc(30*time.Second, stop)
	defer stall.Stop()
	req, err := http.NewRequestWithContext(ctx, "GET", m.URL, nil)
	if err != nil {
		return have, err
	}
	req.Header.Set("User-Agent", "stempc")
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return have, err
	}
	defer res.Body.Close()
	flag := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	switch res.StatusCode {
	case 206:
	case 200:
		flag, have = os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0
	default:
		return have, fmt.Errorf("the server answered %s", res.Status)
	}
	f, err := os.OpenFile(part, flag, 0644)
	if err != nil {
		return have, err
	}
	defer f.Close()
	b := make([]byte, 256<<10)
	for {
		n, e := res.Body.Read(b)
		if n > 0 {
			stall.Reset(30 * time.Second)
			if have+int64(n) > m.Size {
				return have, errors.New("the file is larger than expected")
			}
			if _, err := f.Write(b[:n]); err != nil {
				return have, err
			}
			have += int64(n)
			progress(have)
		}
		if e == io.EOF {
			return have, nil
		}
		if e != nil {
			return have, e
		}
	}
}
