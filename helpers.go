package limedrv

import "C"
import (
	"context"
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/myriadrf/limedrv/limewrap"
	"github.com/racerxdl/fastconvert"
)

const floatSize = 4
const int16Size = 2
const samplesWait = 100

func cleanString(s string) string {
	return strings.Trim(s, "\u0000 ")
}

type channelMessage struct {
	channel   int
	data      []complex64
	data16    []int16
	timestamp uint64
}

func FastI16BufferIQConvert(data []byte) []complex64 {
	itemsToRead := len(data) / 4 // Each complex sample is 2 x int16 (4 bytes)
	out := make([]complex64, itemsToRead)
	const inv32768 = float32(1.0 / 32768.0)

	pos := 0
	for idx := 0; idx < itemsToRead; idx++ {
		r := int16(binary.LittleEndian.Uint16(data[pos : pos+2]))
		i := int16(binary.LittleEndian.Uint16(data[pos+2 : pos+4]))
		out[idx] = complex(float32(r)*inv32768, float32(i)*inv32768)
		pos += 4
	}

	return out
}

func clampI16(v float32) int16 {
	scaled := v * 32767.0
	if scaled > 32767.0 {
		return 32767
	}
	if scaled < -32768.0 {
		return -32768
	}
	return int16(scaled)
}

func ConvertC64toI16(dst []int16, src []complex64) {
	samples := len(src)
	if len(dst)/2 < samples {
		samples = len(dst) / 2
	}

	for idx := 0; idx < samples; idx++ {
		c := src[idx]
		dst[idx*2] = clampI16(real(c))
		dst[idx*2+1] = clampI16(imag(c))
	}
}

func streamTXLoop(ctx context.Context, channel LMSChannel, txCb func([]complex64, int)) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("got panic recovered: ", r)
		}
	}()

	sampleLength := floatSize
	if channel.parent.IQFormat == FormatInt16 || channel.parent.IQFormat == FormatInt12 {
		sampleLength = int16Size
	}

	var buffPtr uintptr
	var i16buff []int16
	var c64buff []complex64

	if sampleLength == int16Size {
		i16buff = make([]int16, fifoSize*2)
		buffPtr = uintptr(unsafe.Pointer(&i16buff[0]))
	} else {
		c64buff = make([]complex64, fifoSize)
		buffPtr = uintptr(unsafe.Pointer(&c64buff[0]))
	}

	rxData := make([]complex64, fifoSize)

	m := limewrap.NewLms_stream_meta_t()
	defer limewrap.DeleteLms_stream_meta_t(m)
	m.SetTimestamp(0)
	m.SetFlushPartialPacket(false)
	m.SetWaitForTimestamp(false)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if txCb != nil {
			txCb(rxData, channel.parentIndex) // Fill buffer
		}

		if sampleLength == floatSize {
			copy(c64buff, rxData)
		} else {
			ConvertC64toI16(i16buff, rxData)
		}

		sentSamples := limewrap.LMS_SendStream(channel.stream, buffPtr, fifoSize, m, samplesWait)
		runtime.KeepAlive(i16buff)
		runtime.KeepAlive(c64buff)

		if sentSamples != fifoSize {
			fmt.Printf("Error sending samples. Expected %d sent %d\n", fifoSize, sentSamples)
		}
	}
}

func streamRXLoop(ctx context.Context, c chan<- channelMessage, channel LMSChannel, send16 bool) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("got panic recovered: ", r)
		}
	}()

	sampleLength := floatSize
	if channel.parent.IQFormat == FormatInt16 || channel.parent.IQFormat == FormatInt12 {
		sampleLength = int16Size
	}
	buff := make([]byte, fifoSize*sampleLength*2) // 16k IQ samples
	buffPtr := uintptr(unsafe.Pointer(&buff[0]))

	m := limewrap.NewLms_stream_meta_t()
	defer limewrap.DeleteLms_stream_meta_t(m)
	m.SetTimestamp(0)
	m.SetFlushPartialPacket(false)
	m.SetWaitForTimestamp(false)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		recvSamples := limewrap.LMS_RecvStream(channel.stream, buffPtr, fifoSize, m, samplesWait)
		runtime.KeepAlive(buff)

		if recvSamples > 0 {
			chunk := buff[:sampleLength*recvSamples*2]
			cm := channelMessage{
				channel:   channel.parentIndex,
				timestamp: m.GetTimestamp(),
			}

			if sampleLength == floatSize {
				cm.data = fastconvert.ByteArrayToComplex64Array(chunk)
			} else {
				if send16 {
					cm.data16 = fastconvert.ByteArrayToInt16LEArray(chunk)
				} else {
					cm.data = FastI16BufferIQConvert(chunk)
				}
			}

			select {
			case c <- cm:
			case <-ctx.Done():
				return
			}
		} else if recvSamples == -1 {
			fmt.Printf("Error receiving samples from channel %d\n", channel.parentIndex)
		}
	}
}

func createLms_range_t() limewrap.Lms_range_t {
	return limewrap.NewLms_range_t()
}

func createLms_stream_t() limewrap.Lms_stream_t {
	return limewrap.NewLms_stream_t()
}

func idev2dev(deviceinfo i_deviceinfo) DeviceInfo {
	deviceStr := cleanString(string(deviceinfo.DeviceName[:64]))
	z := strings.Split(deviceStr, ",")

	var DeviceName string
	var Media string
	var Module string
	var Addr string
	var Serial string

	for i := 0; i < len(z); i++ {
		k := strings.SplitN(z[i], "=", 2)
		if len(k) == 1 {
			if DeviceName == "" {
				DeviceName = cleanString(k[0])
			}
		} else {
			switch strings.ToLower(strings.TrimSpace(k[0])) {
			case "media":
				Media = cleanString(k[1])
			case "module":
				Module = cleanString(k[1])
			case "addr":
				Addr = cleanString(k[1])
			case "serial":
				Serial = cleanString(k[1])
			}
		}
	}

	return DeviceInfo{
		DeviceName:          DeviceName,
		Media:               Media,
		Module:              Module,
		Addr:                Addr,
		Serial:              Serial,
		FirmwareVersion:     cleanString(string(deviceinfo.FirmwareVersion[:16])),
		HardwareVersion:     cleanString(string(deviceinfo.HardwareVersion[:16])),
		GatewareVersion:     cleanString(string(deviceinfo.GatewareVersion[:16])),
		GatewareTargetBoard: cleanString(string(deviceinfo.GatewareTargetBoard[:32])),
		origDevInfo:         deviceinfo,
	}
}
