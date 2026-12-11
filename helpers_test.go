package limedrv

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestFastI16BufferIQConvert(t *testing.T) {
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint16(buf[0:2], uint16(16384))
	neg := int16(-16384)
	binary.LittleEndian.PutUint16(buf[2:4], uint16(neg))
	binary.LittleEndian.PutUint16(buf[4:6], uint16(0))
	binary.LittleEndian.PutUint16(buf[6:8], uint16(32767))

	got := FastI16BufferIQConvert(buf)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if math.Abs(float64(real(got[0])-0.5)) > 1e-4 || math.Abs(float64(imag(got[0])+0.5)) > 1e-4 {
		t.Fatalf("sample 0 = %v, want (0.5 - 0.5i)", got[0])
	}
}

func TestConvertC64toI16Clamping(t *testing.T) {
	src := []complex64{complex(1.0, -1.0), complex(2.0, -2.0), complex(0.5, -0.5)}
	dst := make([]int16, len(src)*2)
	ConvertC64toI16(dst, src)

	if dst[0] != 32767 || dst[1] != -32767 {
		t.Fatalf("sample 0 = (%d, %d), want (32767, -32767)", dst[0], dst[1])
	}
	if dst[2] != 32767 || dst[3] != -32768 {
		t.Fatalf("sample 1 = (%d, %d), want (32767, -32768)", dst[2], dst[3])
	}
}

func TestIDev2DevParsing(t *testing.T) {
	var raw i_deviceinfo
	copy(raw.DeviceName[:], "LimeSDR Mini, media=USB 3.0, module=FT601, serial=1D424F56")
	copy(raw.FirmwareVersion[:], "6")
	copy(raw.HardwareVersion[:], "2")
	copy(raw.GatewareVersion[:], "1.30")
	copy(raw.GatewareTargetBoard[:], "LimeSDR-Mini-Long-Board-Name")

	dev := idev2dev(raw)
	if dev.DeviceName != "LimeSDR Mini" {
		t.Fatalf("DeviceName = %q", dev.DeviceName)
	}
	if dev.Media != "USB 3.0" || dev.Module != "FT601" || dev.Serial != "1D424F56" {
		t.Fatalf("unexpected parsed fields: %+v", dev)
	}
	if dev.GatewareTargetBoard != "LimeSDR-Mini-Long-Board-Name" {
		t.Fatalf("GatewareTargetBoard truncated: %q", dev.GatewareTargetBoard)
	}
}
