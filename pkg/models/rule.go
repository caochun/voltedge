package models

// Rule 规则定义
type Rule struct {
	ID          string                 `yaml:"id" json:"id"`
	Name        string                 `yaml:"name" json:"name"`
	DeviceID    string                 `yaml:"device_id" json:"device_id"`
	SensorID    string                 `yaml:"sensor_id,omitempty" json:"sensor_id,omitempty"`
	Condition   string                 `yaml:"condition" json:"condition"`   // DSL条件表达式
	Action      RuleAction             `yaml:"action" json:"action"`
	Enabled     bool                   `yaml:"enabled" json:"enabled"`
	Priority    int                    `yaml:"priority" json:"priority"`    // 优先级，数字越大优先级越高
	Metadata    map[string]interface{} `yaml:"metadata,omitempty" json:"metadata,omitempty"`
	
	// 编译后的规则（运行时使用）
	Compiled    CompiledRule           `yaml:"-" json:"-"`
}

// RuleAction 规则动作
type RuleAction struct {
	Alert       AlertAction            `yaml:"alert" json:"alert"`
}

// AlertAction 告警动作
type AlertAction struct {
	Level       string                 `yaml:"level" json:"level"`           // "info", "warning", "critical"
	Message     string                 `yaml:"message" json:"message"`
	Metadata    map[string]interface{} `yaml:"metadata,omitempty" json:"metadata,omitempty"`
}

// CompiledRule 编译后的规则
type CompiledRule struct {
	// 匹配函数：输入传感器数据，返回是否匹配
	MatchFunc   func(*SensorData) bool
	// 条件描述（用于日志和事件）
	ConditionDesc string
}

// RuleConfig 规则配置（从YAML/JSON加载）
type RuleConfig struct {
	Rules       []Rule                 `yaml:"rules" json:"rules"`
}

