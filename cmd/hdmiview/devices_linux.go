package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func listVideoNodes(match, explicit string) ([]rawVideo, error) {
	return listVideoNodesAt("/sys/class/video4linux", match, explicit)
}

func listVideoNodesAt(dir, match, explicit string) ([]rawVideo, error) {
	nodes, err := filepath.Glob(filepath.Join(dir, "video*"))
	if err != nil {
		return nil, err
	}
	var out []rawVideo
	for _, n := range nodes {
		nameb, err := os.ReadFile(filepath.Join(n, "name"))
		if err != nil {
			continue
		}
		name := cleanDeviceName(strings.TrimSpace(string(nameb)))
		path := "/dev/" + filepath.Base(n)
		// An explicit path is opened as given, including a metadata node
		// (index != 0). Auto-detection keeps capture nodes only.
		explicitHit := explicit != "" && path == explicit
		idx, _ := os.ReadFile(filepath.Join(n, "index"))
		if !explicitHit && strings.TrimSpace(string(idx)) != "0" {
			continue
		}
		if !explicitHit && match != "" && !strings.Contains(name, match) {
			continue
		}
		usb := ""
		if dest, err := filepath.EvalSymlinks(filepath.Join(n, "device")); err == nil {
			usb = usbParent(dest)
		}
		out = append(out, rawVideo{Path: path, Name: name, USB: usb})
	}
	sortVideos(out)
	return out, nil
}

func listAudioCards() ([]rawAudio, error) {
	text, err := os.ReadFile("/proc/asound/cards")
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return listAudioFrom(string(text), "/sys/class/sound"), nil
}

func listAudioFrom(cards, soundDir string) []rawAudio {
	var out []rawAudio
	for _, c := range parseALSACards(cards) {
		usb := ""
		if dest, err := filepath.EvalSymlinks(filepath.Join(soundDir, fmt.Sprintf("card%d", c.Num), "device")); err == nil {
			usb = usbParent(dest)
		}
		out = append(out, rawAudio{Dev: "plughw:CARD=" + c.ID + ",DEV=0", USB: usb})
	}
	return out
}
