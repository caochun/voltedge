package parser

import (
	"encoding/json"
	"fmt"

	"github.com/voltedge/scada/pkg/models"
)

// SmartParser 智能解析器，自动识别二进制和JSON格式
type SmartParser struct {
	binaryParser *BinaryParser
	jsonParser   *JSONParser
}

// NewSmartParser 创建智能解析器
func NewSmartParser() *SmartParser {
	return &SmartParser{
		binaryParser: NewBinaryParser(),
		jsonParser:   NewJSONParser(),
	}
}

// Parse 解析数据，自动识别格式
func (p *SmartParser) Parse(packet *models.RawDataPacket) ([]*models.SensorData, error) {
	data := packet.Data
	
	// 尝试解析为JSON
	var jsonData interface{}
	if err := json.Unmarshal(data, &jsonData); err == nil {
		// JSON格式，使用JSON解析器
		return p.jsonParser.Parse(packet)
	}
	
	// 尝试解析为二进制格式
	// 检查数据长度和格式
	if len(data) >= 6 {
		// 可能是二进制格式，使用二进制解析器
		result, err := p.binaryParser.Parse(packet)
		if err == nil {
			return result, nil
		}
		// 如果二进制解析失败，返回错误
		return nil, fmt.Errorf("failed to parse as binary: %w", err)
	}
	
	return nil, fmt.Errorf("unknown data format: size=%d", len(data))
}

