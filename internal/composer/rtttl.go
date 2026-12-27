package composer

import (
	"fmt"
	"strconv"
	"strings"
)

// Note stores a Nokia Composer pitch (C..B, or P for a pause), octave,
// duration denominator, and optional sharp. Dotted notes are supported.
type Note struct {
	Pitch          string
	Octave, Length int
	Sharp, Dotted  bool
}

func (n Note) String() string {
	if n.Pitch == "P" {
		return fmt.Sprintf("%dP", n.Length)
	}
	s := fmt.Sprintf("%d%s", n.Length, strings.ToLower(n.Pitch))
	if n.Sharp {
		s += "#"
	}
	s += strconv.Itoa(n.Octave)
	if n.Dotted {
		s += "."
	}
	return s
}

// ParseRTTTL parses the standard name:defaults:notes format.
func ParseRTTTL(src string) (string, int, []Note, error) {
	parts := strings.SplitN(strings.TrimSpace(src), ":", 3)
	if len(parts) != 3 {
		return "", 0, nil, fmt.Errorf("expected name:defaults:notes")
	}
	name := strings.TrimSpace(parts[0])
	tempo, defLen, defOctave := 120, 4, 6
	for _, field := range strings.Split(parts[1], ",") {
		kv := strings.SplitN(strings.TrimSpace(field), "=", 2)
		if len(kv) != 2 {
			continue
		}
		v, err := strconv.Atoi(kv[1])
		if err != nil {
			return "", 0, nil, fmt.Errorf("invalid default %s", kv[0])
		}
		switch strings.ToLower(kv[0]) {
		case "b":
			tempo = v
		case "d":
			defLen = v
		case "o":
			defOctave = v
		}
	}
	if tempo < 25 || tempo > 900 {
		return "", 0, nil, fmt.Errorf("tempo must be 25..900")
	}
	if !validLength(defLen) {
		return "", 0, nil, fmt.Errorf("invalid default duration")
	}
	if defOctave < 0 || defOctave > 8 {
		return "", 0, nil, fmt.Errorf("default octave must be 0..8")
	}
	var notes []Note
	for _, raw := range strings.Split(parts[2], ",") {
		t := strings.TrimSpace(strings.ToLower(raw))
		if t == "" {
			continue
		}
		i := 0
		for i < len(t) && t[i] >= '0' && t[i] <= '9' {
			i++
		}
		length := defLen
		if i > 0 {
			var err error
			length, err = strconv.Atoi(t[:i])
			if err != nil {
				return "", 0, nil, err
			}
		}
		if !validLength(length) {
			return "", 0, nil, fmt.Errorf("invalid note duration in %q", raw)
		}
		if i >= len(t) {
			return "", 0, nil, fmt.Errorf("missing pitch in %q", raw)
		}
		pitch := strings.ToUpper(t[i : i+1])
		i++
		n := Note{Pitch: pitch, Length: length, Octave: defOctave}
		if pitch == "P" {
			n.Octave = 0
		} else if !strings.Contains("CDEFGAB", pitch) {
			return "", 0, nil, fmt.Errorf("invalid pitch in %q", raw)
		}
		if i < len(t) && t[i] == '#' {
			if pitch == "P" {
				return "", 0, nil, fmt.Errorf("pause cannot be sharp")
			}
			n.Sharp = true
			i++
		}
		if i < len(t) && t[i] >= '0' && t[i] <= '8' {
			n.Octave = int(t[i] - '0')
			i++
		}
		if i < len(t) && t[i] == '.' {
			n.Dotted = true
			i++
		}
		if i != len(t) {
			return "", 0, nil, fmt.Errorf("invalid note %q", raw)
		}
		notes = append(notes, n)
	}
	return name, tempo, notes, nil
}

func EncodeRTTTL(name string, tempo int, notes []Note) string {
	name = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(name, ":", ""), ",", ""))
	if name == "" {
		name = "Nokia Tune"
	}
	items := make([]string, len(notes))
	for i, n := range notes {
		items[i] = n.String()
	}
	return fmt.Sprintf("%s:d=4,o=6,b=%d:%s", name, tempo, strings.Join(items, ","))
}
func validLength(n int) bool { return n == 1 || n == 2 || n == 4 || n == 8 || n == 16 || n == 32 }
