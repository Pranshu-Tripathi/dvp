package server

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The browser sends 16 kHz mono signed little-endian samples. Build the WAV
// header here, so the local transcriber only ever consumes that one format.
const voiceLimit = 16000 * 2 * 300

var whisperSlot = make(chan struct{}, 1)

func voiceWAV(samples []byte) []byte {
	wav := make([]byte, 44+len(samples))
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(36+len(samples)))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], 16000)
	binary.LittleEndian.PutUint32(wav[28:], 32000)
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], uint32(len(samples)))
	copy(wav[44:], samples)
	return wav
}

func transcribe(ctx context.Context, samples []byte) (string, error) {
	home, _ := os.UserHomeDir()
	model := cmp.Or(os.Getenv("WHISPER_MODEL"), filepath.Join(home, ".cache", "whisper.cpp", "ggml-large-v3-turbo-q5_0.bin"))
	if info, err := os.Stat(model); err != nil || !info.Mode().IsRegular() {
		return "", errors.New("install a whisper.cpp model and set WHISPER_MODEL on the DV host")
	}
	f, err := os.CreateTemp("", "dv-voice-*.wav")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(voiceWAV(samples))
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, cmp.Or(os.Getenv("WHISPER_BIN"), "whisper-cli"), "-m", model, "-f", f.Name(), "-l", cmp.Or(os.Getenv("WHISPER_LANGUAGE"), "en"), "-nt", "-np", "-sns")
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("check WHISPER_BIN and the local whisper.cpp model: %w", err)
	}
	text := strings.Join(strings.Fields(string(out)), " ")
	if text == "" || strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") {
		return "", errors.New("no speech detected")
	}
	return text, nil
}

func handleTranscribe(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		writeErr(w, 415, errors.New("expected PCM audio"))
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, voiceLimit))
	if err != nil || len(data) == 0 || len(data)%2 != 0 {
		writeErr(w, 400, errors.New("record up to five minutes of audio"))
		return
	}
	select {
	case whisperSlot <- struct{}{}:
		defer func() { <-whisperSlot }()
	default:
		writeErr(w, 429, errors.New("another recording is being transcribed"))
		return
	}
	text, err := transcribe(r.Context(), data)
	if err != nil {
		writeErr(w, 422, err)
		return
	}
	writeJSON(w, 200, map[string]string{"text": text})
}
