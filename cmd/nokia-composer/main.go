package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/lipgloss"
	"nokiacomposer/internal/composer"
)

const tick = 25 * time.Millisecond
const releaseGuess = 145 * time.Millisecond

type app struct {
	notes                               []composer.Note
	cursor, tempo, octave               int
	name, status                        string
	selected                            byte
	active                              byte
	activeStart, lastRepeat, lastAction time.Time
	activeIndex                         int
	shifted                             bool
	shiftArmed                          bool
	inputBuf                            []byte
	player                              *exec.Cmd
}

var (
	ink            = lipgloss.Color("#24152f")
	muted          = lipgloss.Color("#806d88")
	pink           = lipgloss.Color("#ff5ca8")
	cream          = lipgloss.Color("#fff4de")
	mint           = lipgloss.Color("#a6f7cf")
	button         = lipgloss.NewStyle().Padding(0, 2).MarginRight(1).Foreground(cream).Background(lipgloss.Color("#362440")).Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#75577f"))
	buttonSelected = lipgloss.NewStyle().Padding(0, 2).MarginRight(1).Bold(true).Foreground(ink).Background(pink).Border(lipgloss.RoundedBorder()).BorderForeground(cream)
	title          = lipgloss.NewStyle().Bold(true).Foreground(pink)
	subtitle       = lipgloss.NewStyle().Foreground(mint)
	dim            = lipgloss.NewStyle().Foreground(muted)
)

func main() {
	a := app{tempo: 120, octave: 5, name: "untitled", status: "Tap a note on your numpad"}
	if len(os.Args) > 1 {
		data, err := os.ReadFile(os.Args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		n, bpm, notes, err := composer.ParseRTTTL(string(data))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		a.name, a.tempo, a.notes = n, bpm, notes
	}
	if !terminal() {
		fmt.Fprintln(os.Stderr, "Nokia Composer needs an interactive terminal.")
		os.Exit(1)
	}
	old, _ := exec.Command("stty", "-g").Output()
	if err := exec.Command("stty", "-echo", "-icanon", "min", "0", "time", "0").Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer exec.Command("stty", strings.TrimSpace(string(old))).Run()
	fmt.Print("\x1b[?25l\x1b[2J\x1b[>1u")
	defer fmt.Print("\x1b[<u\x1b[0m\x1b[?25h\x1b[2J")
	for {
		a.finishIfReleased(time.Now())
		a.draw()
		fd := int(os.Stdin.Fd())
		var set syscall.FdSet
		set.Bits[fd/64] |= 1 << uint(fd%64)
		tv := syscall.Timeval{Usec: int32(tick.Microseconds())}
		err := syscall.Select(fd+1, &set, nil, nil, &tv)
		if err == nil && set.Bits[fd/64]&(1<<uint(fd%64)) != 0 {
			var ch [8]byte
			count, _ := syscall.Read(fd, ch[:])
			for _, b := range ch[:count] {
				if a.feed(b) {
					return
				}
			}
		}
	}
}

func terminal() bool { s, e := os.Stdin.Stat(); return e == nil && s.Mode()&os.ModeCharDevice != 0 }
func (a *app) feed(b byte) bool {
	if len(a.inputBuf) > 0 || b == 27 {
		a.inputBuf = append(a.inputBuf, b)
		if len(a.inputBuf) == 1 {
			return false
		}
		if len(a.inputBuf) == 2 && a.inputBuf[1] != '[' {
			a.inputBuf = nil
			return false
		}
		if len(a.inputBuf) >= 3 && a.inputBuf[1] == '[' {
			last := a.inputBuf[len(a.inputBuf)-1]
			if last >= '@' && last <= '~' {
				seq := string(a.inputBuf[2 : len(a.inputBuf)-1])
				a.inputBuf = nil
				if last == 'u' {
					fields := strings.Split(seq, ";")
					if len(fields) >= 2 {
						code, _ := strconv.Atoi(fields[0])
						mods, _ := strconv.Atoi(fields[1])
						if code >= '0' && code <= '9' {
							return a.keyShift(byte(code), mods == 2)
						}
					}
				}
				if last == 'D' {
					return a.key('h')
				}
				if last == 'C' {
					return a.key('l')
				}
				if last == 'A' {
					return a.key(']')
				}
				if last == 'B' {
					return a.key('[')
				}
			}
			return false
		}
		return false
	}
	return a.key(b)
}
func (a *app) key(b byte) bool {
	return a.keyShift(b, false)
}
func (a *app) keyShift(b byte, terminalShift bool) bool {
	if b == 3 || b == 'q' {
		a.finishActive(time.Now())
		a.stopAudio()
		return true
	}
	// Shifted top-row digits are commonly delivered as these symbols by terminals.
	shifted := map[byte]byte{'!': '1', '@': '2', '#': '3', '$': '4', '%': '5', '^': '6', '&': '7', '*': '8', '(': '9'}
	half := terminalShift || a.shiftArmed
	if k, ok := shifted[b]; ok {
		b = k
		half = true
	}
	switch b {
	case '7', '8', '9', '4', '5', '6', '1':
		now := time.Now()
		if a.active == b && now.Sub(a.lastRepeat) < 220*time.Millisecond {
			a.lastRepeat = now
			if !a.shifted {
				a.setActiveLength(time.Since(a.activeStart))
			}
			a.preview()
			return false
		}
		// Some terminals delay the first OS key-repeat by about half a second.
		// If the same key returns during that window, extend its note instead
		// of recording a second tap.
		if a.active == 0 && a.selected == b && now.Sub(a.activeStart) < 700*time.Millisecond {
			a.active = b
			a.lastRepeat = now
			if !a.shifted {
				a.setActiveLength(now.Sub(a.activeStart))
			}
			a.preview()
			return false
		}
		a.finishActive(now)
		if a.lastAction.IsZero() == false {
			gap := now.Sub(a.lastAction)
			if gap > 260*time.Millisecond {
				a.insertRest(gap)
			}
		}
		pitches := map[byte]string{'7': "C", '8': "D", '9': "E", '4': "F", '5': "G", '6': "A", '1': "B"}
		note := composer.Note{Pitch: pitches[b], Octave: a.octave, Length: 8}
		if half {
			note.Length = 2
		}
		a.shiftArmed = false
		a.notes = append(a.notes, note)
		a.active = b
		a.selected = b
		a.shifted = half
		a.activeIndex = len(a.notes) - 1
		a.activeStart = now
		a.lastRepeat = now
		a.lastAction = now
		a.cursor = len(a.notes)
		a.status = note.Pitch + " selected · sounding"
		a.preview()
	case '2', '0':
		a.finishActive(time.Now())
		now := time.Now()
		if b == '2' {
			a.notes = append(a.notes, composer.Note{Pitch: "P", Length: 8})
			a.status = "Rest inserted"
		} else {
			a.notes = append(a.notes, composer.Note{Pitch: "P", Length: 4})
			a.status = "Quarter rest inserted"
		}
		a.cursor = len(a.notes)
		a.selected = b
		a.lastAction = now
	case '3':
		a.finishActive(time.Now())
		if len(a.notes) > 0 {
			a.notes = a.notes[:len(a.notes)-1]
			a.cursor = len(a.notes)
		}
		a.status = "Last note removed"
	case 'h', 'a':
		if a.cursor > 0 {
			a.cursor--
		}
		a.finishActive(time.Now())
		a.status = "Note selected for editing"
	case 'l', 'd':
		if a.cursor < len(a.notes) {
			a.cursor++
		}
		a.finishActive(time.Now())
		a.status = "Note selected for editing"
	case 'x', '\x7f', '\b':
		if a.cursor > 0 && len(a.notes) > 0 {
			a.notes = append(a.notes[:a.cursor-1], a.notes[a.cursor:]...)
			a.cursor--
		}
		a.finishActive(time.Now())
	case '+':
		if a.tempo < 400 {
			a.tempo += 5
		}
		a.status = fmt.Sprintf("Tempo %d BPM", a.tempo)
	case '-':
		if a.tempo > 40 {
			a.tempo -= 5
		}
		a.status = fmt.Sprintf("Tempo %d BPM", a.tempo)
	case ']':
		if a.octave < 8 {
			a.octave++
		}
		a.status = fmt.Sprintf("Octave %d", a.octave)
	case '[':
		if a.octave > 0 {
			a.octave--
		}
		a.status = fmt.Sprintf("Octave %d", a.octave)
	case ' ':
		if len(a.notes) > 0 {
			a.finishActive(time.Now())
			a.status = "Playing composition"
			go composer.Play(append([]composer.Note(nil), a.notes...), a.tempo)
		}
	case 'e':
		a.finishActive(time.Now())
		a.export()
	case 'i':
		a.finishActive(time.Now())
		a.importFile()
	case 'w':
		a.finishActive(time.Now())
		a.wav()
	case 's':
		a.finishActive(time.Now())
		a.shiftArmed = true
		a.status = "Shift armed: next note is a half note"
	}
	return false
}

func (a *app) preview() {
	if a.player != nil && a.player.Process != nil {
		_ = a.player.Process.Kill()
	}
	if _, err := exec.LookPath("afplay"); err != nil {
		if _, e := exec.LookPath("ffplay"); e != nil {
			a.status = "No audio player found (install ffplay or afplay)"
			return
		}
	}
	// A responsive short preview fires on every fresh key-down/repeat; Space plays the full phrase.
	n := a.notes[a.activeIndex]
	wav := composer.WAV([]composer.Note{{Pitch: n.Pitch, Octave: n.Octave, Sharp: n.Sharp, Length: 8}}, a.tempo)
	f, err := os.CreateTemp("", "nokia-preview-*.wav")
	if err != nil {
		a.status = err.Error()
		return
	}
	name := f.Name()
	if _, err = f.Write(wav); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		a.status = err.Error()
		return
	}
	if err = f.Close(); err != nil {
		_ = os.Remove(name)
		a.status = err.Error()
		return
	}
	var cmd *exec.Cmd
	if _, err = exec.LookPath("afplay"); err == nil {
		cmd = exec.Command("afplay", name)
	} else {
		cmd = exec.Command("ffplay", "-nodisp", "-autoexit", "-loglevel", "quiet", name)
	}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err = cmd.Start(); err != nil {
		_ = os.Remove(name)
		a.status = "Could not start audio: " + err.Error()
		return
	}
	a.player = cmd
	go func() { _ = cmd.Wait(); _ = os.Remove(name) }()
}
func (a *app) stopAudio() {
	if a.player != nil && a.player.Process != nil {
		_ = a.player.Process.Kill()
	}
}
func (a *app) finishIfReleased(now time.Time) {
	if a.active != 0 && !a.lastRepeat.IsZero() && now.Sub(a.lastRepeat) > releaseGuess {
		a.finishActive(a.lastRepeat.Add(releaseGuess))
	}
}
func (a *app) finishActive(at time.Time) {
	if a.active == 0 {
		return
	}
	end := at
	if at.Sub(a.lastRepeat) > releaseGuess {
		end = a.lastRepeat.Add(releaseGuess)
	}
	if !a.shifted {
		a.setActiveLength(end.Sub(a.activeStart))
	}
	a.active = 0
	a.lastAction = end
	a.status = "Note recorded · next gap becomes a rest"
}
func (a *app) setActiveLength(d time.Duration) {
	if a.activeIndex < 0 || a.activeIndex >= len(a.notes) {
		return
	}
	if d < 150*time.Millisecond {
		a.notes[a.activeIndex].Length = 16
	} else if d < 400*time.Millisecond {
		a.notes[a.activeIndex].Length = 8
	} else if d < 850*time.Millisecond {
		a.notes[a.activeIndex].Length = 4
	} else if d < 1700*time.Millisecond {
		a.notes[a.activeIndex].Length = 2
	} else {
		a.notes[a.activeIndex].Length = 1
	}
}
func (a *app) insertRest(gap time.Duration) {
	n := composer.Note{Pitch: "P", Length: 8}
	if gap > 1300*time.Millisecond {
		n.Length = 2
	} else if gap > 700*time.Millisecond {
		n.Length = 4
	} else if gap > 350*time.Millisecond {
		n.Length = 8
	} else {
		n.Length = 16
	}
	a.notes = append(a.notes, n)
	a.cursor = len(a.notes)
	a.status = "Pause recorded from the gap"
}

func (a *app) draw() {
	var b strings.Builder
	fmt.Fprint(&b, "\x1b[H\x1b[0m")
	b.WriteString(title.Render("  ♫  COMPOSER") + "  " + dim.Render(strings.ToUpper(a.name)) + "\n")
	b.WriteString(subtitle.Render(fmt.Sprintf("  %d BPM     OCTAVE %d     %d notes", a.tempo, a.octave, len(a.notes))) + "\n\n")
	labels := []struct {
		k    byte
		text string
	}{{'7', "C"}, {'8', "D"}, {'9', "E"}, {'4', "F"}, {'5', "G"}, {'6', "A"}, {'1', "B"}, {'2', "REST"}, {'3', "DEL"}}
	for row := 0; row < 3; row++ {
		var cells []string
		for col := 0; col < 3; col++ {
			x := labels[row*3+col]
			txt := fmt.Sprintf("%s  %s", string(x.k), x.text)
			if a.active == x.k {
				cells = append(cells, buttonSelected.Render(txt))
			} else {
				cells = append(cells, button.Render(txt))
			}
		}
		b.WriteString("  " + lipgloss.JoinHorizontal(lipgloss.Top, cells...) + "\n")
	}
	b.WriteString("\n" + dim.Render("  0 = quarter rest     Shift + note = half note     hold = longer note") + "\n")
	b.WriteString(dim.Render("  Numpad: 7 8 9 / 4 5 6 / 1 2 3   ·   2 adds rest   3 deletes") + "\n")
	b.WriteString(dim.Render("  Space play all   ←/→ edit cursor   +/- tempo   i import   e RTTTL   w WAV   q quit") + "\n\n")
	if len(a.notes) > 0 {
		var items []string
		for i, n := range a.notes {
			v := n.String()
			if i == a.cursor {
				v = lipgloss.NewStyle().Bold(true).Foreground(pink).Render("⟦" + v + "⟧")
			}
			items = append(items, v)
		}
		b.WriteString("  " + lipgloss.NewStyle().Width(76).Foreground(cream).Render(strings.Join(items, "   ")) + "\n\n")
	}
	b.WriteString("  " + subtitle.Render("● ") + a.status + "\n")
	fmt.Print(b.String())
}

func (a *app) ask(prompt string) string {
	fmt.Print("\x1b[0m\n" + prompt)
	_ = exec.Command("stty", "echo", "icanon").Run()
	s, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	_ = exec.Command("stty", "-echo", "-icanon", "min", "0", "time", "0").Run()
	return strings.TrimSpace(s)
}
func (a *app) export() {
	p := a.ask("Save RTTTL file (default ringtone.rtttl): ")
	if p == "" {
		p = "ringtone.rtttl"
	}
	if e := os.WriteFile(p, []byte(composer.EncodeRTTTL(a.name, a.tempo, a.notes)+"\n"), 0644); e != nil {
		a.status = e.Error()
	} else {
		a.status = "Saved " + p
	}
}
func (a *app) importFile() {
	p := a.ask("RTTTL file path: ")
	data, e := os.ReadFile(p)
	if e != nil {
		a.status = e.Error()
		return
	}
	n, bpm, notes, e := composer.ParseRTTTL(string(data))
	if e != nil {
		a.status = e.Error()
		return
	}
	a.name, a.tempo, a.notes = n, bpm, notes
	a.cursor = 0
	a.status = "Imported " + filepath.Base(p)
}
func (a *app) wav() {
	p := a.ask("WAV file (default ringtone.wav): ")
	if p == "" {
		p = "ringtone.wav"
	}
	if e := os.WriteFile(p, composer.WAV(a.notes, a.tempo), 0644); e != nil {
		a.status = e.Error()
	} else {
		a.status = "Saved " + p
	}
}
