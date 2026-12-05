package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListVideoNodes(t *testing.T) {
	root := t.TempDir()
	usbA := filepath.Join(root, "usb", "3-1.2", "3-1.2:1.0")
	usbB := filepath.Join(root, "usb", "3-5.1", "3-5.1:1.0")
	for _, p := range []string{usbA, usbB} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	v4l := filepath.Join(root, "v4l")
	writeNode := func(name, index, text, device string) {
		dir := filepath.Join(v4l, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "name"), []byte(text+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "index"), []byte(index+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if device != "" {
			if err := os.Symlink(device, filepath.Join(dir, "device")); err != nil {
				t.Fatal(err)
			}
		}
	}
	writeNode("video1", "0", "MS2109-Pro: MS2109-Pro", usbA)
	writeNode("video6", "1", "MS2109-Pro: MS2109-Pro", usbA) // metadata node
	writeNode("video2", "0", "Integrated Camera: Integrated C", filepath.Join(root, "usb", "3-9", "3-9:1.0"))
	writeNode("video8", "0", "USB Video: USB Video", usbB)

	got, err := listVideoNodesAt(v4l, "MS2109", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != "/dev/video1" || got[0].USB != "3-1.2" || got[0].Name != "MS2109-Pro" {
		t.Fatalf("match MS2109 = %+v", got)
	}
	got, err = listVideoNodesAt(v4l, "USB Video", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].USB != "3-5.1" {
		t.Fatalf("match USB Video = %+v", got)
	}
	// An explicit path is included even when its name does not match.
	if err := os.MkdirAll(filepath.Join(root, "usb", "3-9", "3-9:1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err = listVideoNodesAt(v4l, "MS2109", "/dev/video2")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Path != "/dev/video2" {
		t.Fatalf("explicit path = %+v", got)
	}
	// An explicit path is kept even when it is a metadata node (index != 0).
	got, err = listVideoNodesAt(v4l, "MS2109", "/dev/video6")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != "/dev/video1" || got[1].Path != "/dev/video6" {
		t.Fatalf("explicit metadata node = %+v", got)
	}
}
