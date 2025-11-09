package main

import (
	"fmt"
	"time"

	"github.com/voltedge/scada/internal/storage"
	"github.com/voltedge/scada/pkg/models"
)

func main() {
	// 创建存储
	memStorage := storage.NewMemoryStorage(1000)

	// 创建测试数据
	deviceID := "transformer-001"
	sensors := []struct {
		sensorID string
		value    float64
	}{
		{"sensor_1", 86.00},
		{"sensor_2", 220.00},
	}

	// 保存传感器数据
	for _, sensor := range sensors {
		data := &models.SensorData{
			DeviceID:  deviceID,
			SensorID:  sensor.sensorID,
			Value:     sensor.value,
			Timestamp: time.Now(),
			Metadata:  make(map[string]string),
		}
		memStorage.SaveSensorData(data)
		fmt.Printf("Saved: device=%s, sensor=%s, value=%.2f\n", deviceID, sensor.sensorID, sensor.value)
	}

	// 验证存储
	fmt.Println("\n验证存储结果:")
	for _, sensor := range sensors {
		history := memStorage.GetSensorDataHistory(deviceID, sensor.sensorID, 10)
		fmt.Printf("  device=%s, sensor=%s: history_size=%d\n", deviceID, sensor.sensorID, len(history))
		if len(history) > 0 {
			fmt.Printf("    Latest value: %.2f\n", history[len(history)-1].Value)
		}
	}

	// 验证设备状态
	status, exists := memStorage.GetDeviceStatus(deviceID)
	if exists {
		fmt.Printf("\n设备状态: device=%s, online=%v, sensors=%d\n", deviceID, status.Online, len(status.LatestData))
		for sensorID, value := range status.LatestData {
			fmt.Printf("  sensor=%s, value=%.2f\n", sensorID, value)
		}
	}
}

