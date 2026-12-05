package main

import (
	"errors"
	"fmt"
)

// v4l2Backend captures through V4L2 (video, controls) and ALSA (audio).
type v4l2Backend struct {
	video, audio, match string // --video, --audio, --match
}

func newBackend(video, audio, match string) (captureBackend, error) {
	return &v4l2Backend{video: video, audio: audio, match: match}, nil
}

func (b *v4l2Backend) devices() ([]captureDevice, error) {
	videos, err := listVideoNodes(b.match, b.video)
	if err != nil {
		return nil, err
	}
	if len(videos) == 0 {
		return nil, fmt.Errorf("no video device matching %q", b.match)
	}
	audios, err := listAudioCards()
	if err != nil {
		return nil, err
	}
	return pairByUSB(videos, audios, b.audio), nil
}

func (b *v4l2Backend) videoDevice() (string, error) {
	devs, err := b.devices()
	if err != nil {
		return "", err
	}
	d, err := chooseDevice(devs, b.video)
	if err != nil {
		return "", err
	}
	return d.Video, nil
}

func (b *v4l2Backend) listModes(dev string) ([]videoModeInfo, error) { return listModes(dev) }

func (b *v4l2Backend) openVideo(dev string, mode videoMode) (videoStream, error) {
	return openVideo(dev, mode)
}

func (b *v4l2Backend) listControls(dev string) ([]videoControl, error) { return listControls(dev) }

func (b *v4l2Backend) setControl(dev string, id uint32, value int32) (int32, error) {
	return setControl(dev, id, value)
}

func (b *v4l2Backend) audioDevice() (string, error) {
	if b.audio == "none" {
		return "", errors.New("audio disabled")
	}
	devs, err := b.devices()
	if err != nil {
		return "", err
	}
	d, err := chooseDevice(devs, b.video)
	if err != nil {
		return "", err
	}
	if d.Audio == "" {
		return "", fmt.Errorf("no ALSA card for %s", d.Name)
	}
	return d.Audio, nil
}

func (b *v4l2Backend) runAudio(dev string, h *hub, stop <-chan struct{}) error {
	return runAudioUntil(dev, h, stop)
}
