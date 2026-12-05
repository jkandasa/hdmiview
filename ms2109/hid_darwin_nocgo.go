//go:build darwin && !cgo

package ms2109

import "errors"

// The macOS HID transport needs cgo (IOKit), which cannot be cross-compiled
// here. Release archives are built with CGO_ENABLED=0 and use this stub.
func openTransport(string) (hidTransport, string, error) {
	return nil, "", errors.New("HID access on macOS needs a build with cgo enabled")
}
