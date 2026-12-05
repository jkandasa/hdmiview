package main

import (
	"path/filepath"
	"testing"
)

func TestPairByUSB(t *testing.T) {
	videos := []rawVideo{
		{Path: "/dev/video1", Name: "MS2109-Pro: MS2109-Pro", USB: "3-1.2"},
		{Path: "/dev/video8", Name: "MS2109-Pro: MS2109-Pro", USB: "3-5.1"},
	}
	audios := []rawAudio{
		{Dev: "plughw:CARD=MS2109_1,DEV=0", USB: "3-5.1"},
		{Dev: "plughw:CARD=MS2109,DEV=0", USB: "3-1.2"},
	}
	devs := pairByUSB(videos, audios, "")
	if len(devs) != 2 {
		t.Fatalf("got %d devices", len(devs))
	}
	if devs[0].ID != "3-1.2" || devs[0].Audio != "plughw:CARD=MS2109,DEV=0" {
		t.Fatalf("first = %+v", devs[0])
	}
	if devs[1].ID != "3-5.1" || devs[1].Audio != "plughw:CARD=MS2109_1,DEV=0" {
		t.Fatalf("second = %+v", devs[1])
	}
	if devs[0].Label == devs[1].Label {
		t.Fatalf("identical names need distinct labels, got %q", devs[0].Label)
	}
	chosen, err := chooseDevice(devs, "3-5.1")
	if err != nil || chosen.Video != "/dev/video8" {
		t.Fatalf("choose = %+v, %v", chosen, err)
	}
	if chosen, err = chooseDevice(devs, "/dev/video1"); err != nil || chosen.ID != "3-1.2" {
		t.Fatalf("choose by path = %+v, %v", chosen, err)
	}
	if chosen, err = chooseDevice(devs, "missing"); err != nil || chosen.ID != "3-1.2" {
		t.Fatalf("unknown selection should fall back, got %+v, %v", chosen, err)
	}
	// Same friendly name on both: the first match is used.
	if chosen, err = chooseDevice(devs, "ms2109-pro: ms2109-pro"); err != nil || chosen.Video != "/dev/video1" {
		t.Fatalf("choose by name = %+v, %v", chosen, err)
	}
	devs[1].Name = "USB Video"
	if chosen, err = chooseDevice(devs, "usb video"); err != nil || chosen.ID != "3-5.1" {
		t.Fatalf("choose by unique name = %+v, %v", chosen, err)
	}
	if _, ok := matchDevice(devs, "no-such-device"); ok {
		t.Fatal("unknown name should not match")
	}
	pinned := pairByUSB(videos, audios, "plughw:CARD=X,DEV=0")
	if pinned[0].Audio != "plughw:CARD=X,DEV=0" || pinned[1].Audio != "plughw:CARD=X,DEV=0" {
		t.Fatalf("explicit audio = %+v", pinned)
	}
}

func TestPairFF(t *testing.T) {
	devs := parseDshowDevices(`[dshow @ 0x1] "USB Video" (video)
[dshow @ 0x1]   Alternative name "@device_pnp_\\?\usb#vid_534d&pid_2109&mi_00#7&2"
[dshow @ 0x1] "USB Video" (video)
[dshow @ 0x1]   Alternative name "@device_pnp_\\?\usb#vid_534d&pid_2109&mi_00#8&3"
[dshow @ 0x1] "Integrated Camera" (video)
[dshow @ 0x1]   Alternative name "@device_pnp_\\?\usb#vid_04f2&pid_b6d9&mi_00#6&1"
[dshow @ 0x1] "Digital Audio Interface (USB Digital Audio)" (audio)
[dshow @ 0x1]   Alternative name "@device_cm_{AAA}\wave_{AAA}"
[dshow @ 0x1] "Digital Audio Interface (USB Digital Audio)" (audio)
[dshow @ 0x1]   Alternative name "@device_cm_{BBB}\wave_{BBB}"
[dshow @ 0x1] "Microphone" (audio)
[dshow @ 0x1]   Alternative name "@device_cm_{CCC}\wave_{CCC}"
`)
	got := pairFF(devs, []string{"MS2109", "USB Video"}, []string{"MS2109", "USB Digital Audio"}, "", "")
	if len(got) != 2 {
		t.Fatalf("got %d devices, want the two capture dongles: %+v", len(got), got)
	}
	if got[0].Video != `@device_pnp_\\?\usb#vid_534d&pid_2109&mi_00#7&2` || got[0].Audio != `@device_cm_{AAA}\wave_{AAA}` {
		t.Fatalf("first pair = %+v", got[0])
	}
	if got[1].Audio != `@device_cm_{BBB}\wave_{BBB}` {
		t.Fatalf("second pair = %+v", got[1])
	}
	if got[0].Label == got[1].Label {
		t.Fatal("duplicate names should be labelled apart")
	}

	av := parseAVFDevices(`[AVFoundation indev @ 0x1] AVFoundation video devices:
[AVFoundation indev @ 0x1] [0] FaceTime HD Camera
[AVFoundation indev @ 0x1] [1] MS2109-Pro
[AVFoundation indev @ 0x1] [2] MS2109-Pro
[AVFoundation indev @ 0x1] AVFoundation audio devices:
[AVFoundation indev @ 0x1] [0] MacBook Pro Microphone
[AVFoundation indev @ 0x1] [1] MS2109-Pro
[AVFoundation indev @ 0x1] [2] MS2109-Pro
`)
	got = pairFF(av, []string{"MS2109"}, []string{"MS2109"}, "", "")
	if len(got) != 2 || got[0].Video != "1" || got[0].Audio != "1" || got[1].Video != "2" || got[1].Audio != "2" {
		t.Fatalf("avf pairs = %+v", got)
	}
}

func TestFindFFDevice(t *testing.T) {
	devs := []ffDevice{
		{Name: "USB Video", Alt: "alt-a", Kind: "video"},
		{Name: "USB Video", Alt: "alt-b", Kind: "video"},
		{Name: "USB Digital Audio", Alt: "aud-a", Kind: "audio"},
	}
	d, ok := findFFDevice(devs, "video", "alt-b")
	if !ok || d.Alt != "alt-b" {
		t.Fatalf("alt lookup = %+v, %v", d, ok)
	}
	d, ok = findFFDevice(devs, "video", "USB Video")
	if !ok || d.Alt != "alt-a" {
		t.Fatalf("name lookup should be the first device, got %+v, %v", d, ok)
	}
	if _, ok = findFFDevice(devs, "video", "aud-a"); ok {
		t.Fatal("audio alt must not match a video lookup")
	}
}

func TestParseALSACards(t *testing.T) {
	text := " 0 [MS2109         ]: USB-Audio - MS2109\n" +
		"                      MacroSilicon MS2109 at usb-0000:00:14.0-1.2, high speed\n" +
		" 1 [sofhdadsp      ]: sof-hda-dsp - sof-hda-dsp\n"
	got := parseALSACards(text)
	if len(got) != 2 || got[0].Num != 0 || got[0].ID != "MS2109" || got[1].ID != "sofhdadsp" {
		t.Fatalf("%+v", got)
	}
}

func TestSettingsDevice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := loadSettings(path, videoMode{Format: "MJPG", Width: 1920, Height: 1080, FPS: 30, Quality: 90}, folders{})
	if err := s.setDevice("3-1.2"); err != nil {
		t.Fatal(err)
	}
	id, ch := loadSettings(path, videoMode{Format: "MJPG"}, folders{}).getDevice()
	if id != "3-1.2" {
		t.Fatalf("saved device = %q", id)
	}
	select {
	case <-ch:
		t.Fatal("loaded device channel is already closed")
	default:
	}
}
