package parser

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/voltedge/scada/pkg/models"
)

// JSONParser JSON数据解析器
type JSONParser struct{}

// NewJSONParser 创建JSON解析器
func NewJSONParser() *JSONParser {
	return &JSONParser{}
}

// Parse 解析JSON数据
func (p *JSONParser) Parse(packet *models.RawDataPacket) ([]*models.SensorData, error) {
	// 尝试解析为JSON数组
	var jsonData []map[string]interface{}
	if err := json.Unmarshal(packet.Data, &jsonData); err == nil {
		// 数组格式
		fmt.Printf("[PARSER] [%s] Parsing JSON array: device=%s, items=%d\n", 
			time.Now().Format("2006-01-02 15:04:05"), packet.DeviceID, len(jsonData))
		result := make([]*models.SensorData, 0, len(jsonData))
		for i, item := range jsonData {
			sensorData, err := p.parseItem(packet, item)
			if err != nil {
				fmt.Printf("[PARSER] [%s] Failed to parse item[%d]: %v\n", 
					time.Now().Format("2006-01-02 15:04:05"), i, err)
				continue
			}
			fmt.Printf("[PARSER] [%s] Unpacked sensor: device=%s, sensor=%s, value=%.2f\n", 
				time.Now().Format("2006-01-02 15:04:05"), sensorData.DeviceID, sensorData.SensorID, sensorData.Value)
			result = append(result, sensorData)
		}
		fmt.Printf("[PARSER] [%s] Unpacking complete: device=%s, total_sensors=%d\n", 
			time.Now().Format("2006-01-02 15:04:05"), packet.DeviceID, len(result))
		return result, nil
	}
	
	// 尝试解析为单个对象
	var singleData map[string]interface{}
	if err := json.Unmarshal(packet.Data, &singleData); err == nil {
		fmt.Printf("[PARSER] [%s] Parsing JSON object: device=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), packet.DeviceID)
		sensorData, err := p.parseItem(packet, singleData)
		if err != nil {
			return nil, err
		}
		fmt.Printf("[PARSER] [%s] Unpacked sensor: device=%s, sensor=%s, value=%.2f\n", 
			time.Now().Format("2006-01-02 15:04:05"), sensorData.DeviceID, sensorData.SensorID, sensorData.Value)
		return []*models.SensorData{sensorData}, nil
	}
	
	return nil, fmt.Errorf("failed to parse JSON data")
}

// parseItem 解析单个数据项
func (p *JSONParser) parseItem(packet *models.RawDataPacket, item map[string]interface{}) (*models.SensorData, error) {
	sensorID, ok := item["sensor_id"].(string)
	if !ok {
		return nil, fmt.Errorf("missing sensor_id")
	}
	
	value, ok := item["value"].(float64)
	if !ok {
		// 尝试整数
		if intValue, ok := item["value"].(int); ok {
			value = float64(intValue)
		} else {
			return nil, fmt.Errorf("invalid value type")
		}
	}
	
	timestamp := packet.Timestamp
	if ts, ok := item["timestamp"].(string); ok {
		if parsedTime, err := time.Parse(time.RFC3339, ts); err == nil {
			timestamp = parsedTime
		}
	}
	
	sensorData := &models.SensorData{
		DeviceID:  packet.DeviceID,
		SensorID:  sensorID,
		Value:     value,
		Timestamp: timestamp,
		Metadata:  make(map[string]string),
		RawData:   packet.Data,
	}
	
	// 复制元数据
	if packet.Metadata != nil {
		for k, v := range packet.Metadata {
			sensorData.Metadata[k] = v
		}
	}
	
	// 添加JSON中的其他字段到元数据
	for k, v := range item {
		if k != "sensor_id" && k != "value" && k != "timestamp" {
			if str, ok := v.(string); ok {
				sensorData.Metadata[k] = str
			}
		}
	}
	
	return sensorData, nil
}

