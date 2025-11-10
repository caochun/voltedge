package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/voltedge/scada/internal/util/crc16"
)

const (
	// SamplingFrameSize 样本数据帧固定长度。
	SamplingFrameSize = 1040

	frameHeaderValue uint32 = 0x55AAAA55
	frameTailValue   uint32 = 0x66BBBB66
	payloadSize             = 1024
)

// SamplingFrame 表示1040字节的采样数据帧。
type SamplingFrame struct {
	DeviceCode uint16
	SectorID   uint32
	CRC        uint16
	Payload    [payloadSize]byte
}

// ParseSamplingFrame 从原始字节流解析采样帧，并验证CRC。
func ParseSamplingFrame(raw []byte) (*SamplingFrame, error) {
	frame, ok, err := DecodeSamplingFrame(raw)
	if err != nil {
		return nil, err
	}
	if !ok {
		recalculated := crc16.Sum(frame.Payload[:], frame.SectorID, frame.DeviceCode)
		return nil, fmt.Errorf("crc mismatch: expect 0x%04X, got 0x%04X", frame.CRC, recalculated)
	}
	return frame, nil
}

// DecodeSamplingFrame 解析采样帧并返回CRC是否通过。
func DecodeSamplingFrame(raw []byte) (*SamplingFrame, bool, error) {
	if len(raw) != SamplingFrameSize {
		return nil, false, fmt.Errorf("invalid frame size: expect %d, got %d", SamplingFrameSize, len(raw))
	}

	header := binary.BigEndian.Uint32(raw[:4])
	if header != frameHeaderValue {
		return nil, false, errors.New("invalid frame header")
	}

	tail := binary.BigEndian.Uint32(raw[len(raw)-4:])
	if tail != frameTailValue {
		return nil, false, errors.New("invalid frame tail")
	}

	var frame SamplingFrame
	copy(frame.Payload[:], raw[4:4+payloadSize])

	frame.SectorID = binary.BigEndian.Uint32(raw[4+payloadSize : 4+payloadSize+4])
	frame.DeviceCode = binary.BigEndian.Uint16(raw[4+payloadSize+4 : 4+payloadSize+6])
	frame.CRC = binary.BigEndian.Uint16(raw[4+payloadSize+6 : 4+payloadSize+8])

	calculated := crc16.Sum(frame.Payload[:], frame.SectorID, frame.DeviceCode)
	return &frame, calculated == frame.CRC, nil
}
