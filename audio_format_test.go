package main

import (
	"strings"
	"testing"
)

func TestResolveAudioFormat_DefaultsAndAliases(t *testing.T) {
	cases := []struct {
		in, wantKey, wantMIME, wantExt string
	}{
		{"", "ogg", "audio/ogg", "ogg"},
		{"ogg", "ogg", "audio/ogg", "ogg"},
		{"opus", "opus", "audio/ogg", "ogg"},
		{"mpeg", "mpeg", "audio/mpeg", "mp3"},
		{"mp3", "mpeg", "audio/mpeg", "mp3"},
		{"aac", "aac", "audio/aac", "aac"},
		{"mp4", "mp4", "audio/mp4", "m4a"},
		{"m4a", "mp4", "audio/mp4", "m4a"},
		{"amr", "amr", "audio/amr", "amr"},
		{"MPEG", "mpeg", "audio/mpeg", "mp3"},
	}

	for _, tc := range cases {
		got, err := resolveAudioFormat(tc.in)
		if err != nil {
			t.Fatalf("resolveAudioFormat(%q): unexpected error: %v", tc.in, err)
		}
		if got.Key != tc.wantKey || got.MIME != tc.wantMIME || got.Ext != tc.wantExt {
			t.Fatalf("resolveAudioFormat(%q) = %+v, want key=%s mime=%s ext=%s",
				tc.in, got, tc.wantKey, tc.wantMIME, tc.wantExt)
		}
		if len(got.FFmpegArgs) == 0 {
			t.Fatalf("resolveAudioFormat(%q): empty FFmpegArgs", tc.in)
		}
	}
}

func TestResolveAudioFormat_Invalid(t *testing.T) {
	_, err := resolveAudioFormat("wav")
	if err == nil {
		t.Fatal("expected error for unsupported format")
	}
	if !strings.Contains(err.Error(), "unsupported format") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestResolveAudioFormat_MpegUsesMp3Codec(t *testing.T) {
	got, err := resolveAudioFormat("mpeg")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got.FFmpegArgs, " ")
	if !strings.Contains(joined, "libmp3lame") || !strings.Contains(joined, "-f mp3") {
		t.Fatalf("mpeg args should use libmp3lame/mp3, got: %v", got.FFmpegArgs)
	}
	if strings.Contains(joined, "libopus") {
		t.Fatal("mpeg must not use libopus")
	}
}

func TestResolveAudioFormat_Mp4UsesPipeFriendlyMuxer(t *testing.T) {
	got, err := resolveAudioFormat("mp4")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got.FFmpegArgs, " ")
	if !strings.Contains(joined, "-f mp4") {
		t.Fatalf("mp4 args should use -f mp4, got: %v", got.FFmpegArgs)
	}
	if !strings.Contains(joined, "frag_keyframe") {
		t.Fatalf("mp4 args should use frag_keyframe movflags for pipes, got: %v", got.FFmpegArgs)
	}
	if strings.Contains(joined, "ipod") || strings.Contains(joined, "+faststart") {
		t.Fatalf("mp4 must not use ipod/+faststart (non-seekable), got: %v", got.FFmpegArgs)
	}
}
