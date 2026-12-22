package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// errInvalidAudio marca uma entrada que o ffmpeg não consegue transformar em
// áudio. Tentar de novo com o mesmo arquivo não muda nada, então o handler
// responde 422 e quem chamou não fica reenviando.
var errInvalidAudio = errors.New("invalid audio input")

// errSourceFetch marca uma falha ao baixar a `url` recebida (rede, 403 de URL
// pré-assinada vencida, 5xx do bucket). É transitória: o handler responde 502.
var errSourceFetch = errors.New("could not fetch source audio")

// ffmpegTimeRe lê o `time=` das linhas de progresso do ffmpeg. Âncora no
// `time=`: o ffmpeg 7+ também imprime `elapsed=0:00:00.50`, que não é duração.
var ffmpegTimeRe = regexp.MustCompile(`time=(\S+)`)

var hmsRe = regexp.MustCompile(`^(\d+):(\d+):(\d+(?:\.\d+)?)$`)

// convertAudio converte o áudio para o formato pedido e devolve a duração em
// segundos.
//
// A entrada vai para um arquivo temporário, não para `pipe:0`. O M4A gravado
// no Android (MediaRecorder) guarda o índice (`moov`) no fim do arquivo. Por
// pipe o ffmpeg acha o índice mas não volta para ler o áudio: avisa
// "partial file", sai com código 0 e escreve uma saída vazia.
func convertAudio(inputData []byte, format string) ([]byte, int, audioFormatInfo, error) {
	info, err := resolveAudioFormat(format)
	if err != nil {
		return nil, 0, audioFormatInfo{}, err
	}
	if len(inputData) == 0 {
		return nil, 0, info, fmt.Errorf("%w: empty input", errInvalidAudio)
	}

	input, err := os.CreateTemp("", "audio-input-*")
	if err != nil {
		return nil, 0, info, fmt.Errorf("error creating temp input file: %v", err)
	}
	defer os.Remove(input.Name())
	if _, err := input.Write(inputData); err != nil {
		input.Close()
		return nil, 0, info, fmt.Errorf("error writing temp input file: %v", err)
	}
	if err := input.Close(); err != nil {
		return nil, 0, info, fmt.Errorf("error closing temp input file: %v", err)
	}

	args := []string{"-hide_banner", "-nostdin", "-i", input.Name()}
	args = append(args, info.FFmpegArgs...)
	args = append(args, "pipe:1")
	cmd := exec.Command("ffmpeg", args...)

	outBuffer := bufferPool.Get().(*bytes.Buffer)
	errBuffer := bufferPool.Get().(*bytes.Buffer)
	defer bufferPool.Put(outBuffer)
	defer bufferPool.Put(errBuffer)
	outBuffer.Reset()
	errBuffer.Reset()

	cmd.Stdout = outBuffer
	cmd.Stderr = errBuffer

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		// O ffmpeg terminou sozinho com erro: o arquivo é o problema. Morto por
		// sinal (memória, deploy) é transitório e segue como 500.
		if errors.As(err, &exitErr) && exitErr.Exited() {
			return nil, 0, info, fmt.Errorf("%w: %v, details: %s", errInvalidAudio, err, stderrTail(errBuffer.String()))
		}
		return nil, 0, info, fmt.Errorf("error during conversion: %v, details: %s", err, stderrTail(errBuffer.String()))
	}

	seconds, ok := parseFFmpegDuration(errBuffer.String())
	if !ok {
		return nil, 0, info, fmt.Errorf("%w: no audio decoded, details: %s", errInvalidAudio, stderrTail(errBuffer.String()))
	}

	convertedData := make([]byte, outBuffer.Len())
	copy(convertedData, outBuffer.Bytes())
	return convertedData, int(seconds), info, nil
}

// parseFFmpegDuration lê o último `time=` do stderr. Sem `time=`, com `N/A`
// ou com zero, nada foi decodificado.
func parseFFmpegDuration(stderr string) (float64, bool) {
	all := ffmpegTimeRe.FindAllStringSubmatch(stderr, -1)
	if len(all) == 0 {
		return 0, false
	}
	m := hmsRe.FindStringSubmatch(all[len(all)-1][1])
	if m == nil {
		return 0, false
	}
	hours, _ := strconv.ParseFloat(m[1], 64)
	minutes, _ := strconv.ParseFloat(m[2], 64)
	seconds, _ := strconv.ParseFloat(m[3], 64)
	total := hours*3600 + minutes*60 + seconds
	return total, total > 0
}

// audioErrorStatus escolhe o status HTTP de um erro de entrada ou conversão.
func audioErrorStatus(err error) int {
	switch {
	case errors.Is(err, errSourceFetch):
		return http.StatusBadGateway
	case errors.Is(err, errInvalidAudio):
		return http.StatusUnprocessableEntity
	case strings.Contains(err.Error(), "unsupported format"),
		strings.Contains(err.Error(), "no file, base64 or URL provided"):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

// stderrTail corta o stderr do ffmpeg para caber num log ou numa resposta.
func stderrTail(s string) string {
	s = strings.TrimSpace(s)
	const max = 600
	if len(s) > max {
		return "..." + s[len(s)-max:]
	}
	return s
}
