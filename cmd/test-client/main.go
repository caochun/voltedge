package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"
)

func main() {
	serverURL := flag.String("url", "http://localhost:8080/api/v1/data", "SCADA server URL")
	deviceID := flag.String("device", "transformer-001", "Device ID")
	sensorType := flag.String("type", "binary", "Data type: binary or json")
	count := flag.Int("count", 1, "Number of packets to send")
	interval := flag.Duration("interval", 1*time.Second, "Interval between packets")
	flag.Parse()

	fmt.Printf("Test client starting...\n")
	fmt.Printf("Server URL: %s\n", *serverURL)
	fmt.Printf("Device ID: %s\n", *deviceID)
	fmt.Printf("Data type: %s\n", *sensorType)
	fmt.Printf("Count: %d\n", *count)
	fmt.Printf("Interval: %v\n\n", *interval)

	for i := 0; i < *count; i++ {
		fmt.Printf("Sending packet %d/%d...\n", i+1, *count)
		
		var err error
		if *sensorType == "binary" {
			err = sendBinaryPacket(*serverURL, *deviceID, i)
		} else {
			err = sendJSONPacket(*serverURL, *deviceID, i)
		}
		
		if err != nil {
			fmt.Printf("Error sending packet: %v\n", err)
			continue
		}
		
		fmt.Printf("Packet %d sent successfully\n\n", i+1)
		
		if i < *count-1 {
			time.Sleep(*interval)
		}
	}
	
	fmt.Println("All packets sent!")
}

// sendBinaryPacket 发送二进制数据包
func sendBinaryPacket(url, deviceID string, seq int) error {
	// 构造二进制数据包
	// 格式：Header(4字节) + SensorCount(2字节) + [SensorID(4字节) + Value(8字节)] * N
	
	// 测试数据：温度传感器（sensor_1）和电压传感器（sensor_2）
	// 温度：85度（放大1000倍 = 85000）
	// 电压：220V（放大1000倍 = 220000）
	
	var buf bytes.Buffer
	
	// Header (4字节，可以放序列号或其他标识)
	header := uint32(seq)
	binary.Write(&buf, binary.LittleEndian, header)
	
	// SensorCount (2字节)
	sensorCount := uint16(2)
	binary.Write(&buf, binary.LittleEndian, sensorCount)
	
	// Sensor 1: 温度传感器 (sensor_1 = 1)
	sensorID1 := uint32(1)
	value1 := uint64(86000) // 86度 * 1000 (应该触发 rule_001: value > 85)
	binary.Write(&buf, binary.LittleEndian, sensorID1)
	binary.Write(&buf, binary.LittleEndian, value1)
	
	// Sensor 2: 电压传感器 (sensor_2 = 2)
	sensorID2 := uint32(2)
	value2 := uint64(220000) // 220V * 1000
	binary.Write(&buf, binary.LittleEndian, sensorID2)
	binary.Write(&buf, binary.LittleEndian, value2)
	
	// 将二进制数据编码为base64
	binaryData := buf.Bytes()
	base64Data := base64.StdEncoding.EncodeToString(binaryData)
	
	// 构造JSON请求
	request := map[string]interface{}{
		"device_id": deviceID,
		"data":      base64Data,
	}
	
	return sendHTTPRequest(url, request)
}

// sendJSONPacket 发送JSON格式数据包
func sendJSONPacket(url, deviceID string, seq int) error {
	// 构造JSON格式的传感器数据
	request := map[string]interface{}{
		"device_id": deviceID,
		"data": []map[string]interface{}{
			{
				"sensor_id": "sensor_1", // 使用sensor_1以匹配规则
				"value":     86.0 + float64(seq)*0.1, // 温度逐渐升高，应该触发rule_001
				"timestamp": time.Now().Format(time.RFC3339),
			},
			{
				"sensor_id": "sensor_2", // 使用sensor_2以匹配规则
				"value":     220.0 + float64(seq)*0.5, // 电压逐渐升高
				"timestamp": time.Now().Format(time.RFC3339),
			},
		},
	}
	
	return sendHTTPRequest(url, request)
}

// sendHTTPRequest 发送HTTP请求
func sendHTTPRequest(url string, data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}
	
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	
	req.Header.Set("Content-Type", "application/json")
	
	client := &http.Client{
		Timeout: 10 * time.Second,
	}
	
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}
	
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code: %d, body: %s", resp.StatusCode, string(body))
	}
	
	fmt.Printf("Response: %s\n", string(body))
	return nil
}

