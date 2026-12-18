package server

import (
	"bytes"
	"encoding/binary"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTranscribe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake whisper-cli uses sh")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "whisper-cli")
	script := `#!/bin/sh
[ -f "$4" ] || exit 2
echo "$4" > "$2.log"
echo " local"
echo " design "`
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WHISPER_BIN", bin)
	t.Setenv("WHISPER_MODEL", bin)
	call := func(data []byte, want int) string {
		t.Helper()
		req := httptest.NewRequest("POST", "/", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/octet-stream")
		w := httptest.NewRecorder()
		handleTranscribe(w, req)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call(nil, 400)
	call([]byte{1}, 400)
	call(make([]byte, voiceLimit+2), 400)
	samples := []byte{1, 2, 3, 4}
	wav := voiceWAV(samples)
	if binary.LittleEndian.Uint32(wav[24:]) != 16000 || !bytes.Equal(wav[44:], samples) {
		t.Fatal("bad WAV")
	}
	if got := call(samples, 200); !bytes.Contains([]byte(got), []byte("local design")) {
		t.Fatal(got)
	}
	path, err := os.ReadFile(bin + ".log")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(string(bytes.TrimSpace(path))); !os.IsNotExist(err) {
		t.Fatal("audio retained")
	}
}
