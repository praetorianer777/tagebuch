package api

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func ftyp(brands ...string) []byte {
	box := binary.BigEndian.AppendUint32(nil, uint32(8+4+4*len(brands)))
	box = append(box, "ftyp"...)
	box = append(box, brands[0]...)
	box = append(box, 0, 0, 0, 0)
	for _, b := range brands[1:] {
		box = append(box, b...)
	}
	return append(box, bytes.Repeat([]byte{0}, 64)...)
}

func TestSniffAudio(t *testing.T) {
	for _, tc := range []struct {
		name string
		head []byte
		mime string
		ext  string
	}{
		{"webm", webm, "audio/webm", ".webm"},
		{"mp4 brand", ftyp("mp42", "isom", "mp42"), "audio/mp4", ".m4a"},
		{"m4a without mp4 brand", ftyp("M4A ", "M4A ", "isom", "iso2"), "audio/mp4", ".m4a"},
		{"fragmented iso5", ftyp("iso5", "iso5", "iso6"), "audio/mp4", ".m4a"},
		{"ogg", append([]byte("OggS\x00"), bytes.Repeat([]byte{0}, 64)...), "audio/ogg", ".ogg"},
	} {
		got, ok := sniffAudio(tc.head)
		if !ok || got.mime != tc.mime || got.ext != tc.ext {
			t.Errorf("%s: got %+v %v, want %s %s", tc.name, got, ok, tc.mime, tc.ext)
		}
	}
	if _, ok := sniffAudio([]byte("not audio at all")); ok {
		t.Error("plain text accepted as audio")
	}
}
