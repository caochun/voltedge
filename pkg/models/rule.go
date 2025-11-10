package models

import "time"

const (
	RuleTypeInstant  = "instant"
	RuleTypeDuration = "duration"
	RuleTypeCount    = "count"
)

// Rule 规则定义
type Rule struct {
	ID        string `yaml:"id" json:"id"`
	Name      string `yaml:"name" json:"name"`
	DeviceID  string `yaml:"device_id" json:"device_id"`
	SensorID  string `yaml:"sensor_id,omitempty" json:"sensor_id,omitempty"`
	Condition string `yaml:"condition" json:"condition"` // DSL条件表达式
	Type      string `yaml:"type,omitempty" json:"type,omitempty"`

	// 持续型规则配置
	Duration string `yaml:"duration,omitempty" json:"duration,omitempty"` // 例如 "30s"

	// 计数型规则配置
	Threshold int    `yaml:"threshold,omitempty" json:"threshold,omitempty"`
	Window    string `yaml:"window,omitempty" json:"window,omitempty"` // 例如 "5m"

	Action   RuleAction             `yaml:"action" json:"action"`
	Enabled  bool                   `yaml:"enabled" json:"enabled"`
	Priority int                    `yaml:"priority" json:"priority"` // 优先级，数字越大优先级越高
	Metadata map[string]interface{} `yaml:"metadata,omitempty" json:"metadata,omitempty"`

	// 运行时辅助字段
	DurationValue time.Duration `yaml:"-" json:"-"`
	WindowValue   time.Duration `yaml:"-" json:"-"`

	Compiled CompiledRule `yaml:"-" json:"-"`
}

// RuleAction 规则动作（保留字段，用于扩展元数据）
type RuleAction struct {
	Alert AlertAction `yaml:"alert" json:"alert"`
}

// AlertAction 告警动作（保留字段，可在metadata中传递信息）
type AlertAction struct {
	Level    string                 `yaml:"level" json:"level"`
	Message  string                 `yaml:"message" json:"message"`
	Metadata map[string]interface{} `yaml:"metadata,omitempty" json:"metadata,omitempty"`
}

// CompiledRule 编译后的规则
type CompiledRule struct {
	MatchFunc     func(*SensorData) bool // 匹配函数：输入传感器数据，返回是否匹配
	ConditionDesc string                 // 条件描述（用于日志和事件）
}

// RuleConfig 规则配置（从YAML加载）
type RuleConfig struct {
	Rules []Rule `yaml:"rules" json:"rules"`
}
