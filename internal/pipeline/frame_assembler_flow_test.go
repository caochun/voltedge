package pipeline

import (
	"encoding/binary"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/voltedge/scada/internal/protocol"
	"github.com/voltedge/scada/pkg/models"
)

func TestFrameAssemblerFlow_ReconstructsSamples(t *testing.T) {
	deviceCode := uint16(0x001)
	baseTime := time.Date(2025, 11, 4, 7, 8, 9, 0, time.UTC)

	frames := buildFrames(deviceCode, baseTime)

	flow := NewFrameAssemblerFlow()
	flow.Start()

	go func() {
		for _, frame := range frames {
			flow.In() <- frame
		}
		close(flow.In())
	}()

	var outputs []*models.SensorData
	for elem := range flow.Out() {
		data, ok := elem.(*models.SensorData)
		if !ok {
			t.Fatalf("expected *models.SensorData, got %T", elem)
		}
		outputs = append(outputs, data)
	}

	if want, got := samplesPerSecond*sensorCount, len(outputs); want != got {
		t.Fatalf("unexpected output size, want %d got %d", want, got)
	}

	for i := 0; i < samplesPerSecond; i++ {
		for sensorIdx := 0; sensorIdx < sensorCount; sensorIdx++ {
			index := i*sensorCount + sensorIdx
			data := outputs[index]

			t.Logf("sample=%03d sensor=%s value=%.3f timestamp=%s",
				i, data.SensorID, data.Value, data.Timestamp.Format(time.RFC3339))

			if data.DeviceID != "device-0001" {
				t.Fatalf("unexpected device id: %s", data.DeviceID)
			}

			expectedValue := float64(float32(i*10 + (sensorIdx + 1)))
			if math.Abs(data.Value-expectedValue) > 1e-5 {
				t.Fatalf("sample %d sensor %d: expected value %.2f got %.2f", i, sensorIdx+1, expectedValue, data.Value)
			}

			if data.SensorID != expectedSensorID(sensorIdx) {
				t.Fatalf("unexpected sensor id: %s", data.SensorID)
			}

			if data.Timestamp != baseTime {
				t.Fatalf("unexpected timestamp: %v", data.Timestamp)
			}

			if data.Metadata["sample_index"] != intToString(i) {
				t.Fatalf("unexpected sample index metadata: %s", data.Metadata["sample_index"])
			}
		}
	}
}

func buildFrames(deviceCode uint16, ts time.Time) []*protocol.SamplingFrame {
	totalPayload := make([]byte, framePayloadSize*framePerSecond)

	for i := 0; i < samplesPerSecond; i++ {
		block := makeSampleBlock(i, ts)
		copy(totalPayload[i*blockSize:], block)
	}

	frames := make([]*protocol.SamplingFrame, framePerSecond)

	for i := 0; i < framePerSecond; i++ {
		start := i * framePayloadSize
		end := start + framePayloadSize

		var payload [framePayloadSize]byte
		copy(payload[:], totalPayload[start:end])

		frames[i] = &protocol.SamplingFrame{
			DeviceCode: deviceCode,
			SectorID:   uint32(i),
			CRC:        0, // CRC 在 Flow 中不会再次验证
			Payload:    payload,
		}
	}

	return frames
}

func makeSampleBlock(sampleIndex int, ts time.Time) []byte {
	block := make([]byte, blockSize)

	for sensorIdx := 0; sensorIdx < sensorCount; sensorIdx++ {
		value := float32(sampleIndex*10 + (sensorIdx + 1))
		binary.BigEndian.PutUint32(block[sensorIdx*4:(sensorIdx+1)*4], math.Float32bits(value))
	}

	block[24] = encodeBCD(ts.Year() % 100)
	block[25] = encodeBCD(int(ts.Month()))
	block[26] = encodeBCD(ts.Day())
	block[27] = encodeBCD(ts.Hour())
	block[28] = encodeBCD(ts.Minute())
	block[29] = encodeBCD(ts.Second())

	return block
}

func encodeBCD(value int) byte {
	return byte(((value / 10) << 4) | (value % 10))
}

func expectedSensorID(idx int) string {
	return sensorIDs[idx]
}

var sensorIDs = []string{
	"sensor_1",
	"sensor_2",
	"sensor_3",
	"sensor_4",
	"sensor_5",
	"sensor_6",
}

func intToString(v int) string {
	return strconv.Itoa(v)
}
