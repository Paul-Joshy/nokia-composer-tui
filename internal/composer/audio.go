package composer

import (
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"runtime"
	"time"
)

const sampleRate = 22050

var semitones = map[string]int{"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11}

func midi(n Note) int {
	v := n.Octave*12 + semitones[n.Pitch] + 12
	if n.Sharp {
		v++
	}
	return v
}
func hz(n Note) float64 { return 440 * math.Pow(2, float64(midi(n)-69)/12) }
func duration(n Note, bpm int) time.Duration {
	d := time.Minute / time.Duration(bpm) * 4 / time.Duration(n.Length)
	if n.Dotted {
		d = d * 3 / 2
	}
	return d
}

// WAV writes a mono square-wave rendition using only the Go standard library.
func WAV(notes []Note, bpm int) []byte {
	var pcm []byte
	for _, n := range notes {
		count := int(float64(sampleRate) * duration(n, bpm).Seconds())
		freq := 0.0
		if n.Pitch != "P" {
			freq = hz(n)
		}
		for i := 0; i < count; i++ {
			v := int16(0)
			if freq > 0 && math.Sin(2*math.Pi*freq*float64(i)/sampleRate) >= 0 {
				v = 9000
			} else if freq > 0 {
				v = -9000
			}
			var b [2]byte
			binary.LittleEndian.PutUint16(b[:], uint16(v))
			pcm = append(pcm, b[:]...)
		}
	}
	out := make([]byte, 44+len(pcm))
	copy(out, "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	copy(out[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:], 16)
	binary.LittleEndian.PutUint16(out[20:], 1)
	binary.LittleEndian.PutUint16(out[22:], 1)
	binary.LittleEndian.PutUint32(out[24:], sampleRate)
	binary.LittleEndian.PutUint32(out[28:], sampleRate*2)
	binary.LittleEndian.PutUint16(out[32:], 2)
	binary.LittleEndian.PutUint16(out[34:], 16)
	copy(out[36:], "data")
	binary.LittleEndian.PutUint32(out[40:], uint32(len(pcm)))
	copy(out[44:], pcm)
	return out
}

func Play(notes []Note, bpm int) error {
	f, err := os.CreateTemp("", "nokia-composer-*.wav")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(WAV(notes, bpm)); err != nil {
		f.Close()
		return err
	}
	f.Close()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("afplay", f.Name())
	case "linux":
		if _, e := exec.LookPath("paplay"); e == nil {
			cmd = exec.Command("paplay", f.Name())
		} else {
			cmd = exec.Command("aplay", f.Name())
		}
	default:
		return exec.ErrNotFound
	}
	return cmd.Run()
}
