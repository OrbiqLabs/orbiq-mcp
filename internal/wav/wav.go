// Package wav reads and writes the RIFF/WAVE files exchanged with Orbiq Engine.
//
// The engine speaks 44.1 kHz mono 16-bit PCM. Reference clips may arrive in other
// shapes (stereo, 48 kHz, float32), so Decode accepts PCM8/16/24/32 and IEEE float
// and Normalize brings any clip to the engine's native format.
package wav

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// EngineRate is the sample rate orbiq-engine produces and expects for reference audio.
const EngineRate = 44100

// Audio is mono float32 PCM in [-1, 1].
type Audio struct {
	Rate    int
	Samples []float32
}

// Duration returns the clip length in seconds.
func (a Audio) Duration() float64 {
	if a.Rate == 0 {
		return 0
	}
	return float64(len(a.Samples)) / float64(a.Rate)
}

// Decode parses a WAV file and downmixes it to mono float32.
func Decode(b []byte) (Audio, error) {
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return Audio{}, errors.New("not a RIFF/WAVE file")
	}
	var (
		format, channels, bits uint16
		rate                   uint32
		data                   []byte
		haveFmt                bool
	)
	for off := 12; off+8 <= len(b); {
		id := string(b[off : off+4])
		size := int(binary.LittleEndian.Uint32(b[off+4 : off+8]))
		body := off + 8
		end := body + size
		if end > len(b) {
			end = len(b) // tolerate truncated data chunks written by streaming encoders
		}
		switch id {
		case "fmt ":
			if end-body < 16 {
				return Audio{}, errors.New("fmt chunk too short")
			}
			format = binary.LittleEndian.Uint16(b[body:])
			channels = binary.LittleEndian.Uint16(b[body+2:])
			rate = binary.LittleEndian.Uint32(b[body+4:])
			bits = binary.LittleEndian.Uint16(b[body+14:])
			if format == 0xFFFE && end-body >= 26 { // WAVE_FORMAT_EXTENSIBLE: real format in SubFormat GUID
				format = binary.LittleEndian.Uint16(b[body+24:])
			}
			haveFmt = true
		case "data":
			data = b[body:end]
		}
		off = body + size + size&1
	}
	if !haveFmt || data == nil {
		return Audio{}, errors.New("missing fmt or data chunk")
	}
	if channels == 0 || rate == 0 {
		return Audio{}, errors.New("invalid channel count or sample rate")
	}
	bps := int(bits) / 8
	frame := bps * int(channels)
	if frame == 0 {
		return Audio{}, errors.New("invalid bit depth")
	}
	n := len(data) / frame
	out := make([]float32, n)
	read := func(p []byte) (float32, error) {
		switch {
		case format == 1 && bits == 8:
			return (float32(p[0]) - 128) / 128, nil
		case format == 1 && bits == 16:
			return float32(int16(binary.LittleEndian.Uint16(p))) / 32768, nil
		case format == 1 && bits == 24:
			v := int32(uint32(p[0])<<8|uint32(p[1])<<16|uint32(p[2])<<24) >> 8
			return float32(v) / 8388608, nil
		case format == 1 && bits == 32:
			return float32(int32(binary.LittleEndian.Uint32(p))) / 2147483648, nil
		case format == 3 && bits == 32:
			return math.Float32frombits(binary.LittleEndian.Uint32(p)), nil
		case format == 3 && bits == 64:
			return float32(math.Float64frombits(binary.LittleEndian.Uint64(p))), nil
		}
		return 0, fmt.Errorf("unsupported WAV encoding (format %d, %d bit)", format, bits)
	}
	for i := 0; i < n; i++ {
		var sum float32
		for c := 0; c < int(channels); c++ {
			v, err := read(data[i*frame+c*bps:])
			if err != nil {
				return Audio{}, err
			}
			sum += v
		}
		out[i] = sum / float32(channels)
	}
	return Audio{Rate: int(rate), Samples: out}, nil
}

// Encode writes mono 16-bit PCM WAV.
func Encode(a Audio) []byte {
	var buf bytes.Buffer
	n := len(a.Samples)
	buf.Grow(44 + 2*n)
	w := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	buf.WriteString("RIFF")
	w(uint32(36 + 2*n))
	buf.WriteString("WAVEfmt ")
	w(uint32(16))
	w(uint16(1)) // PCM
	w(uint16(1)) // mono
	w(uint32(a.Rate))
	w(uint32(a.Rate * 2))
	w(uint16(2))
	w(uint16(16))
	buf.WriteString("data")
	w(uint32(2 * n))
	pcm := make([]byte, 2*n)
	for i, s := range a.Samples {
		if s > 1 {
			s = 1
		} else if s < -1 {
			s = -1
		}
		binary.LittleEndian.PutUint16(pcm[2*i:], uint16(int16(math.Round(float64(s)*32767))))
	}
	buf.Write(pcm)
	return buf.Bytes()
}

// Resample converts to the target rate with a windowed-sinc (Lanczos, a=8) kernel,
// low-passing at the lower Nyquist so downsampling does not alias.
func Resample(a Audio, rate int) Audio {
	if a.Rate == rate || len(a.Samples) == 0 {
		return Audio{Rate: rate, Samples: append([]float32(nil), a.Samples...)}
	}
	const taps = 8
	ratio := float64(rate) / float64(a.Rate)
	cutoff := math.Min(1, ratio) // fraction of the source Nyquist that survives
	n := int(math.Round(float64(len(a.Samples)) * ratio))
	out := make([]float32, n)
	half := float64(taps) / cutoff
	sinc := func(x float64) float64 {
		if x == 0 {
			return 1
		}
		px := math.Pi * x
		return math.Sin(px) / px
	}
	for i := range out {
		center := float64(i) / ratio
		lo := int(math.Ceil(center - half))
		hi := int(math.Floor(center + half))
		var acc, norm float64
		for j := lo; j <= hi; j++ {
			if j < 0 || j >= len(a.Samples) {
				continue
			}
			x := (float64(j) - center) * cutoff
			wgt := sinc(x) * sinc(x/taps)
			acc += float64(a.Samples[j]) * wgt
			norm += wgt
		}
		if norm != 0 {
			out[i] = float32(acc / norm)
		}
	}
	return Audio{Rate: rate, Samples: out}
}

// Normalize decodes any supported WAV and returns engine-native 44.1 kHz mono 16-bit bytes.
func Normalize(b []byte) ([]byte, Audio, error) {
	a, err := Decode(b)
	if err != nil {
		return nil, Audio{}, err
	}
	a = Resample(a, EngineRate)
	return Encode(a), a, nil
}

// Concat joins clips (all at the same rate) with gapSec of silence between them.
func Concat(clips []Audio, gapSec float64) Audio {
	if len(clips) == 0 {
		return Audio{Rate: EngineRate}
	}
	rate := clips[0].Rate
	gap := int(gapSec * float64(rate))
	total := 0
	for _, c := range clips {
		total += len(c.Samples)
	}
	out := make([]float32, 0, total+gap*(len(clips)-1))
	for i, c := range clips {
		if i > 0 {
			out = append(out, make([]float32, gap)...)
		}
		out = append(out, fadeEdges(c.Samples, rate)...)
	}
	return Audio{Rate: rate, Samples: out}
}

// fadeEdges applies 5 ms raised-cosine ramps so joins never click.
func fadeEdges(s []float32, rate int) []float32 {
	s = append([]float32(nil), s...)
	n := rate / 200
	if n*2 > len(s) {
		n = len(s) / 2
	}
	for i := 0; i < n; i++ {
		g := float32(0.5 - 0.5*math.Cos(math.Pi*float64(i)/float64(n)))
		s[i] *= g
		s[len(s)-1-i] *= g
	}
	return s
}

// Peaks returns n normalised max-abs buckets, for waveform previews.
func Peaks(a Audio, n int) []float32 {
	out := make([]float32, n)
	if len(a.Samples) == 0 || n == 0 {
		return out
	}
	var max float32
	for i := range out {
		lo := i * len(a.Samples) / n
		hi := (i + 1) * len(a.Samples) / n
		var m float32
		for _, v := range a.Samples[lo:hi] {
			if v < 0 {
				v = -v
			}
			if v > m {
				m = v
			}
		}
		out[i] = m
		if m > max {
			max = m
		}
	}
	if max > 0 {
		for i := range out {
			out[i] /= max
		}
	}
	return out
}
