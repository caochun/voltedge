package pipeline

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/reugn/go-streams"
	"github.com/voltedge/scada/internal/protocol"
	"github.com/voltedge/scada/pkg/models"
)

const (
	samplesPerSecond = 100
	blockSize        = 30
	framePayloadSize = 1024
	framePerSecond   = 3
	sensorCount      = 6
	bufferTTL        = 3 * time.Second
)

// FrameAssemblerFlow 将连续的采样帧组装为 SensorData。
type FrameAssemblerFlow struct {
	in      chan interface{}
	out     chan interface{}
	started bool
	mu      sync.Mutex

	deviceBuffers map[string]*deviceBuffer
}

type deviceBuffer struct {
	bytes       []byte
	frameCount  int
	lastSector  uint32
	lastArrival time.Time
}

// NewFrameAssemblerFlow 创建帧组装流。
func NewFrameAssemblerFlow() *FrameAssemblerFlow {
	return &FrameAssemblerFlow{
		in:            make(chan interface{}),
		out:           make(chan interface{}),
		deviceBuffers: make(map[string]*deviceBuffer),
	}
}

// In 实现Inlet接口。
func (f *FrameAssemblerFlow) In() chan<- interface{} {
	return f.in
}

// Out 实现Outlet接口。
func (f *FrameAssemblerFlow) Out() <-chan interface{} {
	return f.out
}

// Via 实现 Flow 接口。
func (f *FrameAssemblerFlow) Via(flow streams.Flow) streams.Flow {
	f.Start()

	go func() {
		for elem := range f.out {
			flow.In() <- elem
		}
		close(flow.In())
	}()

	return flow
}

// To 连接 Sink。
func (f *FrameAssemblerFlow) To(sink streams.Sink) {
	f.Start()

	go func() {
		for elem := range f.out {
			sink.In() <- elem
		}
		close(sink.In())
	}()
}

// Start 启动处理流程。
func (f *FrameAssemblerFlow) Start() {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !f.started {
		go f.run()
		f.started = true
	}
}

func (f *FrameAssemblerFlow) run() {
	defer close(f.out)

	for elem := range f.in {
		frame, ok := elem.(*protocol.SamplingFrame)
		if !ok {
			continue
		}

		deviceID := fmt.Sprintf("device-%04X", frame.DeviceCode)
		now := time.Now()
		buf := f.ensureBuffer(deviceID)

		if buf.frameCount > 0 && now.Sub(buf.lastArrival) > bufferTTL {
			fmt.Printf("[ASSEMBLER] buffer expired: device=%s stale=%v\n", deviceID, now.Sub(buf.lastArrival))
			buf.reset()
		}

		if buf.frameCount == 0 {
			buf.reset()
		} else {
			expected := buf.lastSector + 1
			if frame.SectorID == 0 && buf.lastSector != 0 {
				fmt.Printf("[ASSEMBLER] device restart detected: device=%s lastSector=%d\n", deviceID, buf.lastSector)
				buf.reset()
			} else if frame.SectorID != expected {
				fmt.Printf("[ASSEMBLER] sector gap detected: device=%s received=%d expected=%d\n",
					deviceID, frame.SectorID, expected)
				buf.reset()
			}
		}

		buf.appendFrame(frame.Payload[:], frame.SectorID, now)

		if buf.frameCount == framePerSecond {
			f.processBuffer(deviceID, buf)
			buf.reset()
		}
	}
}

func (f *FrameAssemblerFlow) ensureBuffer(deviceID string) *deviceBuffer {
	if buf, ok := f.deviceBuffers[deviceID]; ok {
		return buf
	}

	buf := &deviceBuffer{
		bytes: make([]byte, 0, framePayloadSize*framePerSecond),
	}
	f.deviceBuffers[deviceID] = buf
	return buf
}

func (f *FrameAssemblerFlow) processBuffer(deviceID string, buf *deviceBuffer) {
	if len(buf.bytes) < framePayloadSize*framePerSecond {
		// 数据不足三帧，直接丢弃
		fmt.Printf("[ASSEMBLER] insufficient data, drop buffer: device=%s length=%d\n", deviceID, len(buf.bytes))
		return
	}

	sampleBytes := buf.bytes[:samplesPerSecond*blockSize]

	for i := 0; i < samplesPerSecond; i++ {
		offset := i * blockSize
		block := sampleBytes[offset : offset+blockSize]

		measurements := decodeMeasurements(block)
		ts := decodeTimestamp(block[24:30])

		for idx, val := range measurements {
			sensorID := fmt.Sprintf("sensor_%d", idx+1)

			data := &models.SensorData{
				DeviceID:  deviceID,
				SensorID:  sensorID,
				Value:     val,
				Timestamp: ts,
				Metadata: map[string]string{
					"sample_index": fmt.Sprintf("%d", i),
				},
			}

			f.out <- data
		}
	}
}

func decodeMeasurements(block []byte) []float64 {
	values := make([]float64, sensorCount)

	for i := 0; i < sensorCount; i++ {
		start := i * 4
		bits := binaryBigEndianUint32(block[start : start+4])
		values[i] = float64(math.Float32frombits(bits))
	}

	return values
}

func decodeTimestamp(raw []byte) time.Time {
	if len(raw) != 6 {
		return time.Time{}
	}

	year := bcdToInt(raw[0])
	month := bcdToInt(raw[1])
	day := bcdToInt(raw[2])
	hour := bcdToInt(raw[3])
	minute := bcdToInt(raw[4])
	second := bcdToInt(raw[5])

	// 默认基准年为2000
	fullYear := 2000 + year

	t, err := time.ParseInLocation("2006-01-02 15:04:05",
		fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d", fullYear, month, day, hour, minute, second),
		time.UTC,
	)
	if err != nil {
		return time.Time{}
	}

	return t
}

func bcdToInt(b byte) int {
	high := int((b >> 4) & 0x0F)
	low := int(b & 0x0F)
	return high*10 + low
}

func binaryBigEndianUint32(b []byte) uint32 {
	var value uint32
	for _, v := range b {
		value = (value << 8) | uint32(v)
	}
	return value
}

func (b *deviceBuffer) reset() {
	b.bytes = b.bytes[:0]
	b.frameCount = 0
	b.lastSector = 0
	b.lastArrival = time.Time{}
}

func (b *deviceBuffer) appendFrame(payload []byte, sector uint32, now time.Time) {
	b.bytes = append(b.bytes, payload...)
	b.frameCount++
	b.lastSector = sector
	b.lastArrival = now
}
