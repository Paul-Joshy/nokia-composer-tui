package composer

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestRTTTLRoundTrip(t *testing.T) {
	input := "Tune:d=8,o=5,b=140:c5,d#5,16p,4a6."
	name, bpm, notes, err := ParseRTTTL(input)
	if err != nil {
		t.Fatal(err)
	}
	if name != "Tune" || bpm != 140 || len(notes) != 4 {
		t.Fatalf("got %q %d %#v", name, bpm, notes)
	}
	out := EncodeRTTTL(name, bpm, notes)
	_, b2, n2, err := ParseRTTTL(out)
	if err != nil {
		t.Fatal(err)
	}
	if b2 != bpm || len(n2) != len(notes) {
		t.Fatalf("round trip: %s", out)
	}
	for i := range notes {
		if notes[i] != n2[i] {
			t.Errorf("note %d: %#v != %#v", i, notes[i], n2[i])
		}
	}
}
func TestRejectsMalformedRTTTL(t *testing.T) {
	for _, s := range []string{"bad", "x:d=4,b=999:c5", "x:d=3,b=120:c5", "x:d=4,b=120:h5"} {
		if _, _, _, e := ParseRTTTL(s); e == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
func TestWAVHeaderAndSilence(t *testing.T) {
	b := WAV([]Note{{Pitch: "P", Length: 4}}, 120)
	if string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		t.Fatal("invalid WAV header")
	}
	if int(binary.LittleEndian.Uint32(b[40:44])) != len(b)-44 {
		t.Fatal("invalid data length")
	}
	if !bytes.Equal(b[44:], make([]byte, len(b)-44)) {
		t.Fatal("pause should be silent")
	}
}
