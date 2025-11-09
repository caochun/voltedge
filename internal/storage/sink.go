package storage

import (
	"fmt"
	"time"

	"github.com/voltedge/scada/pkg/models"
)

// DataSink 数据存储Sink
type DataSink struct {
	storage *MemoryStorage
	in      chan interface{}
	done    chan struct{}
}

// NewDataSink 创建数据存储Sink
func NewDataSink(storage *MemoryStorage) *DataSink {
	return &DataSink{
		storage: storage,
		in:      make(chan interface{}),
		done:    make(chan struct{}),
	}
}

// In 实现Sink接口
func (s *DataSink) In() chan<- interface{} {
	return s.in
}

// run 运行数据存储
func (s *DataSink) run() {
	defer close(s.done)
	for elem := range s.in {
		sensorData, ok := elem.(*models.SensorData)
		if !ok {
			fmt.Printf("[STORAGE] [%s] Received non-sensor data, skipping\n", 
				time.Now().Format("2006-01-02 15:04:05"))
			continue
		}
		
		fmt.Printf("[STORAGE] [%s] Received sensor data: device=%s, sensor=%s, value=%.2f\n", 
			time.Now().Format("2006-01-02 15:04:05"), sensorData.DeviceID, sensorData.SensorID, sensorData.Value)
		
		// 保存传感器数据（按设备+传感器存储）
		s.storage.SaveSensorData(sensorData)
		
		// 更新设备状态（合并所有传感器的最新数据）
		// 注意：这里每次只更新一个传感器，实际应该合并所有传感器数据
		// 为了简化，这里每次更新一个传感器的最新值
		latestData := make(map[string]float64)
		latestData[sensorData.SensorID] = sensorData.Value
		s.storage.UpdateDeviceStatus(sensorData.DeviceID, true, latestData)
	}
}

// AwaitCompletion 等待完成
func (s *DataSink) AwaitCompletion() {
	<-s.done
}

// Start 启动Sink
func (s *DataSink) Start() {
	go s.run()
}

// Close 关闭Sink
func (s *DataSink) Close() error {
	close(s.in)
	return nil
}

// EventSink 事件存储Sink
type EventSink struct {
	storage *MemoryStorage
	in      chan interface{}
	done    chan struct{}
}

// NewEventSink 创建事件存储Sink
func NewEventSink(storage *MemoryStorage) *EventSink {
	return &EventSink{
		storage: storage,
		in:      make(chan interface{}),
		done:    make(chan struct{}),
	}
}

// In 实现Sink接口
func (s *EventSink) In() chan<- interface{} {
	return s.in
}

// run 运行事件存储
func (s *EventSink) run() {
	defer close(s.done)
	for elem := range s.in {
		event, ok := elem.(*models.Event)
		if !ok {
			continue
		}
		
		// 保存事件
		s.storage.SaveEvent(event)
		
		fmt.Printf("[STORAGE] [%s] Event saved: id=%s, device=%s, rule=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), event.ID, event.DeviceID, event.RuleName)
	}
}

// AwaitCompletion 等待完成
func (s *EventSink) AwaitCompletion() {
	<-s.done
}

// Start 启动Sink
func (s *EventSink) Start() {
	go s.run()
}

// Close 关闭Sink
func (s *EventSink) Close() error {
	close(s.in)
	return nil
}

