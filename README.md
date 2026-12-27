# Nokia Composer TUI

A numpad-first ringtone composer inspired by the seven-note Nokia Composer. The keypad is the instrument: tap a key to hear and record a note, hold it to lengthen it, and pauses between presses are recorded as rests. The active key lights up while it is held.

## Run

```sh
cd ~/dev/nokia-composer-tui
go run ./cmd/nokia-composer
```

To open an RTTTL file at launch, pass its path: `go run ./cmd/nokia-composer song.rtttl`.

## Numpad layout

The pitch arrangement follows the physical computer numpad, from high to low:

```text
  7 C    8 D    9 E
  4 F    5 G    6 A
  1 B    2 rest 3 delete
```

- Press a note key to select it, hear a short preview, and add it to the phrase.
- Hold a note key: OS key repeats estimate the hold time and lengthen the note.
- Quiet gaps between notes are recorded as rests. `2` inserts an eighth rest; `0` inserts a quarter rest.
- Hold Shift while pressing a note for a half note. Terminals with Kitty keyboard support report this directly; shifted number-row symbols work as a fallback. Press `s` to arm a half note if your terminal does not report Shift.
- `Space` plays the full phrase. `←` / `→` move the edit cursor; `↑` / `↓` change octave; `+` / `-` change tempo.
- `i` imports RTTTL, `e` exports RTTTL, `w` exports WAV, and `q` quits.

Playback uses `afplay` on macOS or `ffplay` elsewhere. Turn Num Lock on if your keyboard has it. A terminal that supports raw keyboard input is required. Since traditional terminals do not send key-up events, held duration and rests are inferred from OS key-repeat and key silence timing. On terminals without key-up or modifier reporting, quick repeated taps of the same key can be indistinguishable from holding it; press `s` before a note to force a half note.

## Development

```sh
go test ./...
go build ./cmd/nokia-composer
```

The notation parser and WAV synthesizer are in `internal/composer`. The interface uses Lipgloss for the keypad button styling.
