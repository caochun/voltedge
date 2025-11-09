package models

import "time"

// SensorData 传感器数据
type SensorData struct {
	DeviceID   string            `json:"device_id"`   // 设备ID
	SensorID   string            `json:"sensor_id"`   // 传感器ID
	Value      float64           `json:"value"`       // 传感器数值
	Timestamp  time.Time         `json:"timestamp"`   // 时间戳
	Metadata   map[string]string `json:"metadata"`    // 元数据
	RawData    []byte            `json:"-"`           // 原始二进制数据（不序列化）
}

// DeviceStatus 设备状态
type DeviceStatus struct {
	DeviceID    string            `json:"device_id"`
	Online      bool              `json:"online"`
	LastSeen    time.Time         `json:"last_seen"`
	LatestData  map[string]float64 `json:"latest_data"` // sensor_id -> value
}

// Event 事件
type Event struct {
	ID          string            `json:"id"`
	DeviceID    string            `json:"device_id"`
	SensorID    string            `json:"sensor_id,omitempty"`
	RuleID      string            `json:"rule_id"`
	RuleName    string            `json:"rule_name"`
	EventType   string            `json:"event_type"`   // "threshold", "trend", "combination"
	Value       float64           `json:"value"`
	Condition   string            `json:"condition"`    // 触发的条件描述
	Timestamp   time.Time         `json:"timestamp"`
	Metadata    map[string]string `json:"metadata"`
}

// Alert 告警
type Alert struct {
	ID          string            `json:"id"`
	DeviceID    string            `json:"device_id"`
	SensorID    string            `json:"sensor_id,omitempty"`
	EventID     string            `json:"event_id"`
	RuleID      string            `json:"rule_id"`
	RuleName    string            `json:"rule_name"`
	Level       string            `json:"level"`        // "info", "warning", "critical"
	Message     string            `json:"message"`
	Status      string            `json:"status"`       // "active", "resolved"
	CreatedAt   time.Time         `json:"created_at"`
	ResolvedAt  *time.Time        `json:"resolved_at,omitempty"`
	Metadata    map[string]string `json:"metadata"`
}

// RawDataPacket 原始数据包
type RawDataPacket struct {
	DeviceID    string            `json:"device_id"`
	Protocol    string            `json:"protocol"`    // "http", "mqtt"
	Data        []byte            `json:"data"`       // 二进制数据
	Timestamp   time.Time         `json:"timestamp"`
	Metadata    map[string]string `json:"metadata"`
}

