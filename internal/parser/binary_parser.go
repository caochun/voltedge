package parser

import (
	"encoding/binary"
	"fmt"
	"time"

	"github.com/voltedge/scada/pkg/models"
)

// BinaryParser 二进制数据解析器
// 这是一个示例实现，假设二进制格式为：
// [Header(4字节)] [SensorCount(2字节)] [Sensor1] [Sensor2] ...
// Sensor格式: [SensorID(4字节)] [Value(8字节float64)]
type BinaryParser struct {
	// 可以根据实际格式配置
	byteOrder binary.ByteOrder
}

// NewBinaryParser 创建二进制解析器
func NewBinaryParser() *BinaryParser {
	return &BinaryParser{
		byteOrder: binary.LittleEndian, // 默认小端序
	}
}

// Parse 解析二进制数据
func (p *BinaryParser) Parse(packet *models.RawDataPacket) ([]*models.SensorData, error) {
	data := packet.Data
	
	if len(data) < 6 {
		return nil, fmt.Errorf("data too short: %d bytes", len(data))
	}
	
	// 跳过Header（4字节）
	offset := 4
	
	// 读取传感器数量（2字节）
	sensorCount := int(p.byteOrder.Uint16(data[offset : offset+2]))
	offset += 2
	
	// 每个传感器数据：SensorID(4字节) + Value(8字节)
	sensorSize := 4 + 8
	
	if len(data) < offset+sensorCount*sensorSize {
		return nil, fmt.Errorf("data incomplete: expected %d bytes, got %d", 
			offset+sensorCount*sensorSize, len(data))
	}
	
	result := make([]*models.SensorData, 0, sensorCount)
	
	fmt.Printf("[PARSER] [%s] Parsing binary data: device=%s, sensor_count=%d\n", 
		time.Now().Format("2006-01-02 15:04:05"), packet.DeviceID, sensorCount)
	
	for i := 0; i < sensorCount; i++ {
		// 读取SensorID（4字节）
		sensorIDInt := p.byteOrder.Uint32(data[offset : offset+4])
		sensorID := fmt.Sprintf("sensor_%d", sensorIDInt)
		offset += 4
		
		// 读取Value（8字节float64）
		value := p.byteOrder.Uint64(data[offset : offset+8])
		floatValue := float64(int64(value)) / 1000.0 // 假设值被放大1000倍存储
		offset += 8
		
		sensorData := &models.SensorData{
			DeviceID:  packet.DeviceID,
			SensorID:  sensorID,
			Value:     floatValue,
			Timestamp: packet.Timestamp,
			Metadata:  make(map[string]string),
			RawData:   packet.Data,
		}
		
		// 复制元数据
		if packet.Metadata != nil {
			for k, v := range packet.Metadata {
				sensorData.Metadata[k] = v
			}
		}
		
		fmt.Printf("[PARSER] [%s] Unpacked sensor: device=%s, sensor=%s, value=%.2f\n", 
			time.Now().Format("2006-01-02 15:04:05"), sensorData.DeviceID, sensorData.SensorID, sensorData.Value)
		
		result = append(result, sensorData)
	}
	
	fmt.Printf("[PARSER] [%s] Unpacking complete: device=%s, total_sensors=%d\n", 
		time.Now().Format("2006-01-02 15:04:05"), packet.DeviceID, len(result))
	
	return result, nil
}

// SetByteOrder 设置字节序
func (p *BinaryParser) SetByteOrder(order binary.ByteOrder) {
	p.byteOrder = order
}

