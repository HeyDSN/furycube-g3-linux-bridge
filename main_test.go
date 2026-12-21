package main

import (
	"bytes"
	"encoding/hex"
	"os"
	"testing"
)

// Report descriptor of the G3 dongle's vendor interface, read from the real device.
const g3Descriptor = "05010980a101850105011981298315002501950375018106950175058101c0050c0901a1018502150026800319002a8003751095018100c0050a0900a101850319a029a015002500750895048102c0050b0900a1018504190129019537b102850519022902950eb1028506190329039508b1028507190429049507b102850819052905953ab102850919062906953fb102850a190729079507b102850b190829089507b102850c190929099509b1028510190a290a9507b10285a0190b290b9507b1028522190c290c953fb102c0"

// Report descriptor of the wired G3 (1d57:2266, BEKEN G3) vendor interface.
const g3WiredDescriptor = "05010980a101850105011981298315002501950375018102950175058101c0050c0901a1018502150026800319002a8003751095018100c0050a0900a101850319a029a015002500750895048102c0050b0900a1018504190129019533b102850519022902950cb1028506190329039508b1028507190429049507b102850819052905953ab102850919062906953fb102850a190729079507b102850b190829089507b102850c190929099505b1028510190a290a9507b10285a0190b290b9507b102c0"

func TestFeatureSizesWired(t *testing.T) {
	desc, _ := hex.DecodeString(g3WiredDescriptor)
	got := featureSizes(desc)
	want := map[byte]int{0x04: 52, 0x05: 13, 0x06: 9, 0x08: 59, 0x0C: 6, 0xA0: 8}
	for id, size := range want {
		if got[id] != size {
			t.Errorf("wired report %#x: got %d bytes, want %d", id, got[id], size)
		}
	}
}

func TestFeatureSizes(t *testing.T) {
	desc, _ := hex.DecodeString(g3Descriptor)
	got := featureSizes(desc)
	want := map[byte]int{0x04: 56, 0x05: 15, 0x06: 9, 0x07: 8, 0x08: 59, 0x09: 64, 0x0A: 8, 0x0B: 8, 0x0C: 10, 0x10: 8, 0xA0: 8}
	for id, size := range want {
		if got[id] != size {
			t.Errorf("report %#x: got %d bytes, want %d", id, got[id], size)
		}
	}
}

func testHub(t *testing.T) (*hub, *[][]byte) {
	t.Helper()
	h := newHub(false)
	var sent [][]byte
	h.writeFn = func(_ *os.File, pkt []byte) error { sent = append(sent, pkt); return nil }
	h.file, _ = os.Open(os.DevNull)
	h.dev = &deviceInfo{conn: connWireless, sizes: map[byte]int{0x04: 56, 0x08: 59, 0x0C: 10, 0xA0: 8}}
	return h, &sent
}

func TestForwardPadsAndTruncates(t *testing.T) {
	h, sent := testHub(t)
	long := append([]byte{0x04, 0x38}, bytes.Repeat([]byte{0x11}, 70)...)
	if !h.forward(g3DeviceID, long) {
		t.Fatal("forward failed")
	}
	if len((*sent)[0]) != 56 || (*sent)[0][0] != 0x04 {
		t.Errorf("DPI report not cut to 56 bytes: %d", len((*sent)[0]))
	}
	if !h.forward(g3DeviceID, []byte{0x0C, 0x0A, 0x01}) {
		t.Fatal("forward short failed")
	}
	if got := (*sent)[1]; len(got) != 10 || got[2] != 0x01 || got[9] != 0 {
		t.Errorf("short report not zero padded: % x", got)
	}
}

func TestForwardRefusals(t *testing.T) {
	h, sent := testHub(t)
	if h.forward(0x01, []byte{0x04, 0}) {
		t.Error("wrong device id accepted")
	}
	if h.forward(g3DeviceID, []byte{0xA0, 0}) {
		t.Error("calibration report 0xA0 accepted")
	}
	if h.forward(g3DeviceID, []byte{0x07, 0}) {
		t.Error("report with no size accepted")
	}
	h.file = nil
	if h.forward(g3DeviceID, []byte{0x04, 0}) {
		t.Error("write accepted with no mouse attached")
	}
	if len(*sent) != 0 {
		t.Errorf("nothing should have been written, got %d writes", len(*sent))
	}
}
