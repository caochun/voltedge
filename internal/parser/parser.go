package parser

import (
	"fmt"
	"sync"
	"time"

	"github.com/reugn/go-streams"
	"github.com/voltedge/scada/pkg/models"
)

// Parser 数据解析器接口
type Parser interface {
	// Parse 解析二进制数据为传感器数据列表
	Parse(packet *models.RawDataPacket) ([]*models.SensorData, error)
}

// ParserFlow 解析器Flow
type ParserFlow struct {
	parser Parser
	in     chan interface{}
	out    chan interface{}
	started bool
	mu     sync.Mutex
}

// NewParserFlow 创建解析器Flow
func NewParserFlow(parser Parser) *ParserFlow {
	return &ParserFlow{
		parser:  parser,
		in:      make(chan interface{}),
		out:     make(chan interface{}),
		started: false,
	}
}

// Start 启动解析器Flow
func (f *ParserFlow) Start() {
	f.mu.Lock()
	defer f.mu.Unlock()
	
	if !f.started {
		go f.run()
		f.started = true
	}
}

// Via 实现Flow接口
func (f *ParserFlow) Via(flow streams.Flow) streams.Flow {
	f.Start()
	
	// 将解析器的输出连接到下一个Flow的输入
	go func() {
		for elem := range f.out {
			flow.In() <- elem
		}
		close(flow.In())
	}()
	
	return flow
}

// To 实现Flow接口
func (f *ParserFlow) To(sink streams.Sink) {
	f.Start()
	
	go func() {
		for elem := range f.out {
			sink.In() <- elem
		}
		close(sink.In())
	}()
}

// In 实现Inlet接口
func (f *ParserFlow) In() chan<- interface{} {
	return f.in
}

// Out 实现Outlet接口
func (f *ParserFlow) Out() <-chan interface{} {
	return f.out
}

// run 运行解析器
func (f *ParserFlow) run() {
	defer close(f.out)
	
	for elem := range f.in {
		packet, ok := elem.(*models.RawDataPacket)
		if !ok {
			continue
		}
		
		// 解析数据
		sensorDataList, err := f.parser.Parse(packet)
		if err != nil {
			// 解析失败，记录错误日志
			fmt.Printf("[PARSER] [%s] Parse error: device=%s, error=%v\n", 
				time.Now().Format("2006-01-02 15:04:05"), packet.DeviceID, err)
			continue
		}
		
		// 输出解析后的数据
		fmt.Printf("[PARSER] [%s] Parsed successfully: device=%s, sensors=%d\n", 
			time.Now().Format("2006-01-02 15:04:05"), packet.DeviceID, len(sensorDataList))
		for _, data := range sensorDataList {
			fmt.Printf("[PARSER] [%s] Sensor data: device=%s, sensor=%s, value=%.2f\n", 
				time.Now().Format("2006-01-02 15:04:05"), data.DeviceID, data.SensorID, data.Value)
			f.out <- data
		}
	}
}

