package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// rawVideo is one V4L2 capture node (index 0) before it is paired with audio.
type rawVideo struct {
	Path string // /dev/videoN
	Name string
	USB  string // USB device, e.g. 3-1.2; empty when unknown
}

// rawAudio is one ALSA card before it is paired with a video node.
type rawAudio struct {
	Dev string // plughw:CARD=...,DEV=0
	USB string
}

// cleanDeviceName turns the V4L2 name "MS2109-Pro: MS2109-Pro" into "MS2109-Pro".
func cleanDeviceName(name string) string {
	left, right, ok := strings.Cut(name, ": ")
	if ok && left == right {
		return left
	}
	return name
}

// usbParent returns the USB device id (3-1.2) from a sysfs device path.
// Interface nodes look like 3-1.2:1.0; their parent is the device.
func usbParent(sysfsPath string) string {
	if sysfsPath == "" {
		return ""
	}
	base := filepath.Base(sysfsPath)
	if strings.Contains(base, ":") {
		base = filepath.Base(filepath.Dir(sysfsPath))
	}
	if strings.Contains(base, "-") {
		return base
	}
	return ""
}

// pairByUSB pairs each video node with the ALSA card on the same USB device.
// An explicit audio device (the --audio flag) is used for every node instead.
// "none" leaves audio empty.
func pairByUSB(videos []rawVideo, audios []rawAudio, explicitAudio string) []captureDevice {
	out := make([]captureDevice, 0, len(videos))
	for _, v := range videos {
		audio := ""
		switch explicitAudio {
		case "none":
		case "":
			for _, a := range audios {
				if v.USB != "" && a.USB == v.USB {
					audio = a.Dev
					break
				}
			}
		default:
			audio = explicitAudio
		}
		id := v.USB
		if id == "" {
			id = v.Path
		}
		out = append(out, captureDevice{ID: id, Name: v.Name, Video: v.Path, Audio: audio})
	}
	seen := map[string][]int{}
	for i := range out {
		seen[out[i].ID] = append(seen[out[i].ID], i)
	}
	for _, idxs := range seen {
		if len(idxs) < 2 {
			continue
		}
		for _, i := range idxs {
			out[i].ID = out[i].Video
		}
	}
	return withLabels(out)
}

// resolveDevice lists the connected dongles and applies the saved selection.
func resolveDevice(be captureBackend, id string) (captureDevice, []captureDevice, error) {
	devs, err := be.devices()
	if err != nil {
		return captureDevice{}, nil, err
	}
	d, err := chooseDevice(devs, id)
	if err != nil {
		return captureDevice{}, devs, err
	}
	return d, devs, nil
}

// matchDevice reports the device selected names. selected matches an id, a
// video path, or a device name (the --video flag on Windows and macOS is a
// name). ok is false when nothing matches, including when selected is empty.
func matchDevice(devs []captureDevice, selected string) (captureDevice, bool) {
	if selected == "" {
		return captureDevice{}, false
	}
	for _, d := range devs {
		if d.ID == selected || d.Video == selected || strings.EqualFold(d.Name, selected) {
			return d, true
		}
	}
	low := strings.ToLower(selected)
	for _, d := range devs {
		if strings.Contains(strings.ToLower(d.Name), low) {
			return d, true
		}
	}
	return captureDevice{}, false
}

// chooseDevice picks the selected device. An unknown or empty selection
// uses the first device.
func chooseDevice(devs []captureDevice, selected string) (captureDevice, error) {
	if len(devs) == 0 {
		return captureDevice{}, fmt.Errorf("no capture device found")
	}
	if d, ok := matchDevice(devs, selected); ok {
		return d, nil
	}
	return devs[0], nil
}

func withLabels(devs []captureDevice) []captureDevice {
	counts := map[string]int{}
	for _, d := range devs {
		counts[d.Name]++
	}
	for i, d := range devs {
		devs[i].Label = d.Name
		if counts[d.Name] < 2 {
			continue
		}
		extra := d.Video
		if len(extra) > 48 || strings.Contains(extra, `\`) {
			extra = fmt.Sprintf("%d", i+1)
		}
		devs[i].Label = d.Name + " (" + extra + ")"
	}
	return devs
}

// pairFF builds the selectable list from an ffmpeg device listing.
// Video and audio candidates are name substrings (match, MS2109, USB Video).
// explicitVideo is included even when it matches no candidate. explicitAudio
// overrides pairing; "none" leaves audio empty.
func pairFF(devs []ffDevice, videoCands, audioCands []string, explicitVideo, explicitAudio string) []captureDevice {
	videos := filterFF(devs, "video", videoCands, explicitVideo)
	audios := filterFF(devs, "audio", audioCands, "")
	used := make([]bool, len(audios))
	take := func(pred func(ffDevice) bool) (ffDevice, bool) {
		for i, a := range audios {
			if used[i] || !pred(a) {
				continue
			}
			used[i] = true
			return a, true
		}
		return ffDevice{}, false
	}
	var out []captureDevice
	var leftover []int
	for _, v := range videos {
		d := captureDevice{ID: ffKey(v), Name: v.Name, Video: ffKey(v)}
		switch {
		case explicitAudio == "none":
		case explicitAudio != "":
			d.Audio = explicitAudio
		default:
			if a, ok := take(func(a ffDevice) bool { return strings.EqualFold(a.Name, v.Name) }); ok {
				d.Audio = ffKey(a)
				break
			}
			if a, ok := take(func(a ffDevice) bool {
				return strings.Contains(strings.ToLower(a.Name), strings.ToLower(v.Name))
			}); ok {
				d.Audio = ffKey(a)
				break
			}
			leftover = append(leftover, len(out))
		}
		out = append(out, d)
	}
	for _, idx := range leftover {
		if a, ok := take(func(ffDevice) bool { return true }); ok {
			out[idx].Audio = ffKey(a)
		}
	}
	return withLabels(out)
}

func filterFF(devs []ffDevice, kind string, cands []string, explicit string) []ffDevice {
	var out []ffDevice
	for _, d := range devs {
		if d.Kind != kind {
			continue
		}
		if explicit != "" && ffExplicit(d, explicit) {
			out = append(out, d)
			continue
		}
		for _, c := range cands {
			if c != "" && strings.Contains(strings.ToLower(d.Name), strings.ToLower(c)) {
				out = append(out, d)
				break
			}
		}
	}
	return out
}

func ffExplicit(d ffDevice, explicit string) bool {
	if d.Name == explicit || d.Alt == explicit {
		return true
	}
	return explicit != "" && strings.Contains(strings.ToLower(d.Name), strings.ToLower(explicit))
}

func ffKey(d ffDevice) string {
	if d.Alt != "" {
		return d.Alt
	}
	return d.Name
}

// findFFDevice looks up a device in an already-fetched listing. The capture
// path passes the alternative name (unique when several devices share a
// friendly name), so that match wins over the friendly name.
func findFFDevice(devs []ffDevice, kind, name string) (ffDevice, bool) {
	if name == "" {
		return ffDevice{}, false
	}
	for _, d := range devs {
		if d.Kind == kind && d.Alt == name {
			return d, true
		}
	}
	for _, d := range devs {
		if d.Kind == kind && d.Name == name {
			return d, true
		}
	}
	return ffDevice{}, false
}

// parseALSACards reads /proc/asound/cards lines into card number and id.
func parseALSACards(text string) []struct {
	Num int
	ID  string
} {
	var out []struct {
		Num int
		ID  string
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if !strings.Contains(line, "[") || !strings.Contains(line, "]") {
			continue
		}
		// Only the card header is indented with a number: " 0 [MS2109         ]:"
		trim := strings.TrimSpace(line)
		if trim == "" || trim[0] < '0' || trim[0] > '9' {
			continue
		}
		var num int
		if _, err := fmt.Sscanf(trim, "%d", &num); err != nil {
			continue
		}
		i := strings.Index(line, "[")
		j := strings.Index(line, "]")
		if i < 0 || j <= i {
			continue
		}
		out = append(out, struct {
			Num int
			ID  string
		}{num, strings.TrimSpace(line[i+1 : j])})
	}
	return out
}

func videoNum(path string) int {
	n := 0
	fmt.Sscanf(filepath.Base(path), "video%d", &n)
	return n
}

func sortVideos(v []rawVideo) {
	sort.Slice(v, func(i, j int) bool { return videoNum(v[i].Path) < videoNum(v[j].Path) })
}
