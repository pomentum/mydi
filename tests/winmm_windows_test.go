package mydi_test

import (
	"errors"
	"testing"

	"github.com/pomentum/mydi"
	"github.com/pomentum/mydi/src"
)

// The machine's own devices listed, and Windows's software synth opened and sent All Notes Off and system exclusive. No other port is
// opened: a device's may be in use, and a General MIDI reset would change how it is set up.
func TestWindowsListsItsDevicesAndOpensAnOutput(t *testing.T) {
	ports, err := mydi.System{}.Ports()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ports: %+v", ports)
	for _, port := range ports {
		if port.ID != "microsoft-gs-wavetable-synth" {
			continue
		}
		out, err := mydi.System{}.OpenOut(port.ID)
		if err != nil {
			t.Fatalf("%s: %v", port.ID, err)
		}
		if err := out.Write([]byte{0xB0, 123, 0}); err != nil {
			t.Fatalf("%s: %v", port.ID, err)
		}
		// a General MIDI reset and the longest one, each given back by the driver before Write returns, and short messages after
		longest := append(append([]byte{0xF0, 0x7D}, make([]byte, 1023)...), 0xF7)
		for _, message := range [][]byte{{0xF0, 0x7E, 0x7F, 0x09, 0x01, 0xF7}, longest, {0xB0, 123, 0}, {0xF0, 0x7E, 0x7F, 0x09, 0x01, 0xF7}} {
			if err := out.Write(message); err != nil {
				t.Fatalf("%s: % X: %v", port.ID, message[:min(len(message), 8)], err)
			}
		}
		if err := out.Write(append(longest, 0xF7)); !errors.Is(err, src.ErrCannotSend) {
			t.Fatalf("%s: a message past the longest: %v", port.ID, err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Skip("this machine has no software synth")
}
