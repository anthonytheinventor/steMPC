package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
)

const engineRate = 44100

type wavInfo struct {
	rate, channels, bits, format int
	dataOff, frames              int64
}

func (w wavInfo) seconds() float64 { return float64(w.frames) / float64(w.rate) }

// wavHeader reads the chunks up to the audio, without reading the audio.
func wavHeader(path string) (w wavInfo, err error) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return
	}
	h := make([]byte, 12)
	if _, err = io.ReadFull(f, h); err != nil || string(h[:4]) != "RIFF" || string(h[8:]) != "WAVE" {
		return w, errors.New("not a WAV file")
	}
	le := binary.LittleEndian
	for off := int64(12); off+8 <= st.Size(); {
		if _, err = f.ReadAt(h[:8], off); err != nil {
			return
		}
		n := int64(le.Uint32(h[4:]))
		switch string(h[:4]) {
		case "fmt ":
			b := make([]byte, min(n, 40))
			if len(b) < 16 {
				return w, errors.New("damaged WAV file")
			}
			if _, err = f.ReadAt(b, off+8); err != nil {
				return
			}
			w.format, w.channels, w.rate, w.bits = int(le.Uint16(b)), int(le.Uint16(b[2:])), int(le.Uint32(b[4:])), int(le.Uint16(b[14:]))
			if w.format == 0xFFFE && len(b) >= 26 {
				w.format = int(le.Uint16(b[24:]))
			}
		case "data":
			okPCM := w.format == 1 && (w.bits == 8 || w.bits == 16 || w.bits == 24 || w.bits == 32)
			if !(okPCM || w.format == 3 && w.bits == 32) || w.channels < 1 || w.channels > 8 || w.rate < 8000 || w.rate > 384000 {
				return w, errors.New("this kind of WAV isn't supported")
			}
			w.dataOff = off + 8
			w.frames = min(n, st.Size()-w.dataOff) / int64(w.channels*w.bits/8)
			if w.frames == 0 {
				return w, errors.New("the sample is empty")
			}
			return w, nil
		}
		off += 8 + n + n&1
	}
	return w, errors.New("no audio in this WAV file")
}

// readStereo loads a WAV as left and right at the engine's rate. Mono is doubled; channels past two are ignored.
func readStereo(path string) (l, r []float32, err error) { return readStereoMax(path, 1e9) }

func readStereoMax(path string, seconds int64) (l, r []float32, err error) {
	w, err := wavHeader(path)
	if err != nil {
		return
	}
	w.frames = min(w.frames, seconds*int64(w.rate))
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	bs := w.bits / 8
	fr := bs * w.channels
	rd := bufio.NewReaderSize(io.NewSectionReader(f, w.dataOff, w.frames*int64(fr)), 1<<20)
	l, r = make([]float32, w.frames), make([]float32, w.frames)
	b := make([]byte, fr)
	le := binary.LittleEndian
	one := func(p []byte) float32 {
		switch {
		case w.format == 3:
			v := math.Float32frombits(le.Uint32(p))
			if v != v || v > 1e6 || v < -1e6 {
				return 0
			}
			return v
		case bs == 1:
			return (float32(p[0]) - 128) / 128
		case bs == 2:
			return float32(int16(le.Uint16(p))) / 32768
		case bs == 3:
			return float32(int32(uint32(p[0])<<8|uint32(p[1])<<16|uint32(p[2])<<24)>>8) / 8388608
		}
		return float32(float64(int32(le.Uint32(p))) / 2147483648)
	}
	for i := range l {
		if _, err = io.ReadFull(rd, b); err != nil {
			return nil, nil, err
		}
		l[i] = one(b)
		r[i] = l[i]
		if w.channels > 1 {
			r[i] = one(b[bs:])
		}
	}
	if w.rate != engineRate {
		l, r = resample(l, w.rate, engineRate), resample(r, w.rate, engineRate)
	}
	return l, r, nil
}

// resample is a windowed-sinc converter; offline quality, fine for the few minutes a sample lasts.
func resample(x []float32, from, to int) []float32 {
	ratio := float64(from) / float64(to)
	cut := math.Min(1, 1/ratio) * 0.97
	half := int(math.Ceil(32 / cut))
	out := make([]float32, int(float64(len(x))/ratio))
	// one table of the kernel, linearly interpolated
	const res = 512
	tab := make([]float64, half*res+2)
	for i := range tab {
		t := float64(i) / res
		if t >= float64(half) {
			break
		}
		s := cut
		if t > 0 {
			s = math.Sin(math.Pi*t*cut) / (math.Pi * t)
		}
		u := t / float64(half)
		tab[i] = s * (0.42 + 0.5*math.Cos(math.Pi*u) + 0.08*math.Cos(2*math.Pi*u))
	}
	for i := range out {
		c := float64(i) * ratio
		k0 := int(c)
		var s float64
		for k := max(0, k0-half+1); k <= min(len(x)-1, k0+half); k++ {
			d := math.Abs(c-float64(k)) * res
			j := int(d)
			if j < half*res {
				s += float64(x[k]) * (tab[j] + (tab[j+1]-tab[j])*(d-float64(j)))
			}
		}
		out[i] = float32(s)
	}
	return out
}

func header(w io.Writer, frames, bits, format int) {
	h := make([]byte, 44)
	le := binary.LittleEndian
	n := frames * 2 * bits / 8
	copy(h, "RIFF")
	le.PutUint32(h[4:], uint32(36+n))
	copy(h[8:], "WAVEfmt ")
	le.PutUint32(h[16:], 16)
	le.PutUint16(h[20:], uint16(format))
	le.PutUint16(h[22:], 2)
	le.PutUint32(h[24:], engineRate)
	le.PutUint32(h[28:], uint32(engineRate*2*bits/8))
	le.PutUint16(h[32:], uint16(2*bits/8))
	le.PutUint16(h[34:], uint16(bits))
	copy(h[36:], "data")
	le.PutUint32(h[40:], uint32(n))
	w.Write(h)
}

// writeWav writes stereo audio: 32-bit float for the engine, or 24-bit for MPC.
func writeWav(path string, l, r []float32, float bool, gain float32) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return
	}
	w := bufio.NewWriterSize(f, 1<<20)
	if float {
		header(w, len(l), 32, 3)
	} else {
		header(w, len(l), 24, 1)
	}
	var b [4]byte
	for i := range l {
		for _, v := range [2]float32{l[i], r[i]} {
			if float {
				binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
				w.Write(b[:4])
				continue
			}
			q := int32(math.Round(float64(max(-1, min(1, v*gain))) * 8388607))
			b[0], b[1], b[2] = byte(q), byte(q>>8), byte(q>>16)
			w.Write(b[:3])
		}
	}
	if err = w.Flush(); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return
}

// writeRaw writes 16-bit stereo without a header, what the plugin plays.
func writeRaw(path string, l, r []float32) error {
	b := make([]byte, 0, len(l)*4)
	for i := range l {
		for _, v := range [2]float32{l[i], r[i]} {
			b = binary.LittleEndian.AppendUint16(b, uint16(int16(max(-1, min(1, v))*32767)))
		}
	}
	return writeAtomic(path, string(b))
}
