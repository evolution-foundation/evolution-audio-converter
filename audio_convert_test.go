package main

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// makeM4A gera um M4A AAC mono de `seconds` segundos. faststart=false deixa o
// `moov` no fim, como grava o MediaRecorder do Android.
func makeM4A(t *testing.T, seconds string, faststart bool) []byte {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não instalado")
	}
	out := filepath.Join(t.TempDir(), "in.m4a")
	args := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=" + seconds,
		"-c:a", "aac", "-b:a", "64k", "-ac", "1"}
	if faststart {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, out)
	if b, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg fixture: %v: %s", err, b)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestConvertAudio_M4AWithMoovAtEnd(t *testing.T) {
	data := makeM4A(t, "8", false)
	if bytes.Index(data, []byte("moov")) < bytes.Index(data, []byte("mdat")) {
		t.Fatal("fixture deveria ter o moov depois do mdat")
	}

	for _, format := range []string{"ogg", "mp4"} {
		out, duration, _, err := convertAudio(data, format)
		if err != nil {
			t.Fatalf("format %s: %v", format, err)
		}
		if duration != 8 {
			t.Fatalf("format %s: duração = %d, quer 8", format, duration)
		}
		if len(out) < 10_000 {
			t.Fatalf("format %s: saída de %d bytes, áudio não foi convertido", format, len(out))
		}
	}
}

func TestConvertAudio_M4AFaststart(t *testing.T) {
	out, duration, _, err := convertAudio(makeM4A(t, "3", true), "ogg")
	if err != nil {
		t.Fatal(err)
	}
	if duration != 3 || len(out) == 0 {
		t.Fatalf("duração %d, %d bytes", duration, len(out))
	}
}

func TestConvertAudio_InvalidInputIs422(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não instalado")
	}
	cases := map[string][]byte{
		"vazio":    {},
		"lixo":     []byte("<html>403 Forbidden</html>"),
		"truncado": makeM4A(t, "4", false)[:2000],
	}
	for name, data := range cases {
		_, _, _, err := convertAudio(data, "ogg")
		if !errors.Is(err, errInvalidAudio) {
			t.Fatalf("%s: erro = %v, quer errInvalidAudio", name, err)
		}
		if got := audioErrorStatus(err); got != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status = %d, quer 422", name, got)
		}
	}
}

func TestParseFFmpegDuration(t *testing.T) {
	cases := []struct {
		stderr string
		want   float64
		ok     bool
	}{
		{"size=  10KiB time=00:00:01.00 bitrate=1\nsize=  20KiB time=00:00:12.34 bitrate=1", 12.34, true},
		// ffmpeg 7+: o `elapsed=` não pode virar duração.
		{"size=0KiB time=N/A bitrate=N/A speed=N/A elapsed=0:00:00.01", 0, false},
		{"Stream mapping: nada", 0, false},
		{"size=0KiB time=00:00:00.00 bitrate=N/A", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseFFmpegDuration(tc.stderr)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("parseFFmpegDuration(%q) = %v,%v; quer %v,%v", tc.stderr, got, ok, tc.want, tc.ok)
		}
	}
}

func TestAudioErrorStatus(t *testing.T) {
	if got := audioErrorStatus(errSourceFetch); got != http.StatusBadGateway {
		t.Fatalf("fetch = %d", got)
	}
	if got := inputErrorStatus(errSourceFetch); got != http.StatusBadGateway {
		t.Fatalf("input fetch = %d", got)
	}
	if got := inputErrorStatus(errors.New("no file, base64 or URL provided")); got != http.StatusBadRequest {
		t.Fatalf("input sem arquivo = %d", got)
	}
	if got := audioErrorStatus(errors.New("error during conversion: signal: killed")); got != http.StatusInternalServerError {
		t.Fatalf("morto por sinal = %d", got)
	}
}
