package main

import (
	"fmt"
	"strings"
)

type audioFormatInfo struct {
	Key        string   // normalized key returned in API (ogg, mpeg, aac, mp4, amr, opus)
	MIME       string   // WhatsApp-compatible Content-Type
	Ext        string   // file extension without dot
	FFmpegArgs []string // args between input and output (no -i / pipe paths)
}

func resolveAudioFormat(format string) (audioFormatInfo, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		f = "ogg"
	}

	switch f {
	case "ogg":
		return audioFormatInfo{
			Key:  "ogg",
			MIME: "audio/ogg",
			Ext:  "ogg",
			FFmpegArgs: []string{
				"-f", "ogg", "-vn", "-c:a", "libopus",
				"-b:a", "128k", "-ar", "48000", "-ac", "1",
				"-application", "voip",
				"-map_metadata", "-1", "-map_chapters", "-1",
			},
		}, nil
	case "opus":
		return audioFormatInfo{
			Key:  "opus",
			MIME: "audio/ogg",
			Ext:  "ogg",
			FFmpegArgs: []string{
				"-f", "ogg", "-vn", "-c:a", "libopus",
				"-b:a", "128k", "-ar", "48000", "-ac", "1",
				"-application", "voip",
				"-map_metadata", "-1", "-map_chapters", "-1",
			},
		}, nil
	case "mpeg", "mp3":
		return audioFormatInfo{
			Key:  "mpeg",
			MIME: "audio/mpeg",
			Ext:  "mp3",
			FFmpegArgs: []string{
				"-f", "mp3", "-vn", "-c:a", "libmp3lame",
				"-b:a", "128k", "-ar", "44100", "-ac", "1",
				"-write_xing", "0",
				"-map_metadata", "-1", "-map_chapters", "-1",
			},
		}, nil
	case "aac":
		return audioFormatInfo{
			Key:  "aac",
			MIME: "audio/aac",
			Ext:  "aac",
			FFmpegArgs: []string{
				"-f", "adts", "-vn", "-c:a", "aac",
				"-b:a", "128k", "-ar", "44100", "-ac", "1",
				"-map_metadata", "-1", "-map_chapters", "-1",
			},
		}, nil
	case "mp4", "m4a":
		return audioFormatInfo{
			Key:  "mp4",
			MIME: "audio/mp4",
			Ext:  "m4a",
			FFmpegArgs: []string{
				"-f", "mp4", "-vn", "-c:a", "aac",
				"-b:a", "128k", "-ar", "44100", "-ac", "1",
				"-movflags", "frag_keyframe+empty_moov+default_base_moof",
				"-map_metadata", "-1", "-map_chapters", "-1",
			},
		}, nil
	case "amr":
		return audioFormatInfo{
			Key:  "amr",
			MIME: "audio/amr",
			Ext:  "amr",
			FFmpegArgs: []string{
				"-f", "amr", "-vn", "-c:a", "libopencore_amrnb",
				"-ar", "8000", "-ac", "1", "-b:a", "12.2k",
				"-map_metadata", "-1", "-map_chapters", "-1",
			},
		}, nil
	default:
		return audioFormatInfo{}, fmt.Errorf(
			"unsupported format %q; allowed: ogg, opus, mpeg, mp3, aac, mp4, m4a, amr",
			format,
		)
	}
}
