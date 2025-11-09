package storage

import (
	"fmt"
	"sync"
	"time"

	"github.com/voltedge/scada/pkg/models"
)

// MemoryStorage 内存存储
type MemoryStorage struct {
	mu              sync.RWMutex
	
	// 设备状态
	deviceStatuses  map[string]*models.DeviceStatus
	
	// 传感器数据（最近N条，用于趋势计算等）
	sensorDataHistory map[string][]*models.SensorData // key: device_id:sensor_id
	
	// 事件记录
	events          []*models.Event
	
	// 告警记录
	alerts          map[string]*models.Alert // key: alert_id
	activeAlerts    map[string]*models.Alert // key: device_id:rule_id
	
	// 配置
	maxHistorySize  int // 每个传感器保留的最大历史数据条数
}

// NewMemoryStorage 创建内存存储
func NewMemoryStorage(maxHistorySize int) *MemoryStorage {
	if maxHistorySize <= 0 {
		maxHistorySize = 1000 // 默认保留1000条
	}
	
	return &MemoryStorage{
		deviceStatuses:    make(map[string]*models.DeviceStatus),
		sensorDataHistory: make(map[string][]*models.SensorData),
		events:            make([]*models.Event, 0),
		alerts:            make(map[string]*models.Alert),
		activeAlerts:      make(map[string]*models.Alert),
		maxHistorySize:    maxHistorySize,
	}
}

// UpdateDeviceStatus 更新设备状态
func (s *MemoryStorage) UpdateDeviceStatus(deviceID string, online bool, latestData map[string]float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	status, exists := s.deviceStatuses[deviceID]
	if !exists {
		status = &models.DeviceStatus{
			DeviceID:   deviceID,
			LatestData: make(map[string]float64),
		}
		s.deviceStatuses[deviceID] = status
		fmt.Printf("[STORAGE] [%s] New device registered: device=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), deviceID)
	}
	
	status.Online = online
	status.LastSeen = time.Now()
	if latestData != nil {
		for sensorID, value := range latestData {
			status.LatestData[sensorID] = value
		}
		fmt.Printf("[STORAGE] [%s] Device status updated: device=%s, online=%v, sensors=%d\n", 
			time.Now().Format("2006-01-02 15:04:05"), deviceID, online, len(status.LatestData))
	}
}

// SaveSensorData 保存传感器数据
func (s *MemoryStorage) SaveSensorData(data *models.SensorData) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	key := data.DeviceID + ":" + data.SensorID
	history := s.sensorDataHistory[key]
	
	// 添加到历史记录
	history = append(history, data)
	
	// 限制历史记录大小
	if len(history) > s.maxHistorySize {
		history = history[len(history)-s.maxHistorySize:]
	}
	
	s.sensorDataHistory[key] = history
	
	fmt.Printf("[STORAGE] [%s] Sensor data saved: device=%s, sensor=%s, value=%.2f, history_size=%d\n", 
		time.Now().Format("2006-01-02 15:04:05"), data.DeviceID, data.SensorID, data.Value, len(history))
}

// GetSensorDataHistory 获取传感器历史数据
func (s *MemoryStorage) GetSensorDataHistory(deviceID, sensorID string, limit int) []*models.SensorData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	key := deviceID + ":" + sensorID
	history := s.sensorDataHistory[key]
	
	if limit > 0 && limit < len(history) {
		return history[len(history)-limit:]
	}
	
	return history
}

// SaveEvent 保存事件
func (s *MemoryStorage) SaveEvent(event *models.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	s.events = append(s.events, event)
}

// GetEvents 获取事件列表
func (s *MemoryStorage) GetEvents(limit int) []*models.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	if limit <= 0 || limit > len(s.events) {
		limit = len(s.events)
	}
	
	// 返回最近的事件
	start := len(s.events) - limit
	if start < 0 {
		start = 0
	}
	
	result := make([]*models.Event, limit)
	copy(result, s.events[start:])
	
	// 反转顺序，最新的在前
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	
	return result
}

// SaveAlert 保存告警
func (s *MemoryStorage) SaveAlert(alert *models.Alert) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	s.alerts[alert.ID] = alert
	
	if alert.Status == "active" {
		key := alert.DeviceID + ":" + alert.RuleID
		s.activeAlerts[key] = alert
	} else {
		key := alert.DeviceID + ":" + alert.RuleID
		delete(s.activeAlerts, key)
	}
}

// GetAlert 获取告警
func (s *MemoryStorage) GetAlert(alertID string) (*models.Alert, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	alert, exists := s.alerts[alertID]
	return alert, exists
}

// GetActiveAlerts 获取活跃告警
func (s *MemoryStorage) GetActiveAlerts() []*models.Alert {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	result := make([]*models.Alert, 0, len(s.activeAlerts))
	for _, alert := range s.activeAlerts {
		result = append(result, alert)
	}
	
	return result
}

// GetAllAlerts 获取所有告警
func (s *MemoryStorage) GetAllAlerts(limit int) []*models.Alert {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	alerts := make([]*models.Alert, 0, len(s.alerts))
	for _, alert := range s.alerts {
		alerts = append(alerts, alert)
	}
	
	if limit > 0 && limit < len(alerts) {
		// 简单实现：返回前limit个
		return alerts[:limit]
	}
	
	return alerts
}

// GetDeviceStatus 获取设备状态
func (s *MemoryStorage) GetDeviceStatus(deviceID string) (*models.DeviceStatus, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	status, exists := s.deviceStatuses[deviceID]
	return status, exists
}

// GetAllDeviceStatuses 获取所有设备状态
func (s *MemoryStorage) GetAllDeviceStatuses() map[string]*models.DeviceStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	result := make(map[string]*models.DeviceStatus)
	for k, v := range s.deviceStatuses {
		result[k] = v
	}
	
	return result
}

