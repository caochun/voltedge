package rule

import (
	"fmt"
	"sync"
	"time"

	"github.com/voltedge/scada/pkg/models"
)

// Engine 规则引擎
type Engine struct {
	rules      map[string]*models.Rule // key: rule_id
	deviceRules map[string][]*models.Rule // key: device_id
	sensorRules map[string][]*models.Rule // key: device_id:sensor_id
	mu         sync.RWMutex
	compiler   *Compiler
}

// NewEngine 创建规则引擎
func NewEngine() *Engine {
	return &Engine{
		rules:       make(map[string]*models.Rule),
		deviceRules: make(map[string][]*models.Rule),
		sensorRules: make(map[string][]*models.Rule),
		compiler:    NewCompiler(),
	}
}

// LoadRules 加载规则
func (e *Engine) LoadRules(rules []models.Rule) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	
	// 清空现有规则
	e.rules = make(map[string]*models.Rule)
	e.deviceRules = make(map[string][]*models.Rule)
	e.sensorRules = make(map[string][]*models.Rule)
	
	// 加载新规则
	for i := range rules {
		// 使用索引避免取地址问题
		rule := &rules[i]
		fmt.Printf("[RULE] [%s] Loading rule: id=%s, name=%s, device=%s, sensor=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), rule.ID, rule.Name, rule.DeviceID, rule.SensorID)
		if err := e.addRule(rule); err != nil {
			return fmt.Errorf("failed to add rule %s: %w", rule.ID, err)
		}
	}
	
	return nil
}

// addRule 添加规则
func (e *Engine) addRule(rule *models.Rule) error {
	// 编译规则
	compiled, err := e.compiler.Compile(rule)
	if err != nil {
		return fmt.Errorf("failed to compile rule: %w", err)
	}
	
	rule.Compiled = compiled
	
	// 存储规则
	e.rules[rule.ID] = rule
	
	// 索引规则
	deviceKey := rule.DeviceID
	e.deviceRules[deviceKey] = append(e.deviceRules[deviceKey], rule)
	
	if rule.SensorID != "" {
		sensorKey := rule.DeviceID + ":" + rule.SensorID
		e.sensorRules[sensorKey] = append(e.sensorRules[sensorKey], rule)
		fmt.Printf("[RULE] [%s] Rule indexed: id=%s, device=%s, sensor=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), rule.ID, rule.DeviceID, rule.SensorID)
	} else {
		fmt.Printf("[RULE] [%s] Rule indexed (no sensor): id=%s, device=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), rule.ID, rule.DeviceID)
	}
	
	return nil
}

// GetRules 获取所有规则
func (e *Engine) GetRules() []*models.Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()
	
	rules := make([]*models.Rule, 0, len(e.rules))
	for _, rule := range e.rules {
		rules = append(rules, rule)
	}
	
	return rules
}

// GetRule 获取规则
func (e *Engine) GetRule(ruleID string) (*models.Rule, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	
	rule, exists := e.rules[ruleID]
	return rule, exists
}

// MatchRules 匹配规则
func (e *Engine) MatchRules(data *models.SensorData) []*models.Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()
	
	var matchedRules []*models.Rule
	
	// 查找设备规则
	deviceRules := e.deviceRules[data.DeviceID]
	fmt.Printf("[RULE] [%s] Device rules found: device=%s, count=%d\n", 
		time.Now().Format("2006-01-02 15:04:05"), data.DeviceID, len(deviceRules))
	for i, r := range deviceRules {
		fmt.Printf("[RULE] [%s] Device rule[%d]: id=%s, sensor=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), i, r.ID, r.SensorID)
	}
	
	// 查找传感器规则
	sensorKey := data.DeviceID + ":" + data.SensorID
	sensorRules := e.sensorRules[sensorKey]
	fmt.Printf("[RULE] [%s] Sensor rules found: key=%s, count=%d\n", 
		time.Now().Format("2006-01-02 15:04:05"), sensorKey, len(sensorRules))
	for i, r := range sensorRules {
		fmt.Printf("[RULE] [%s] Sensor rule[%d]: id=%s, sensor=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), i, r.ID, r.SensorID)
	}
	
	// 合并规则（去重）
	ruleMap := make(map[string]*models.Rule)
	for _, rule := range deviceRules {
		ruleMap[rule.ID] = rule
	}
	for _, rule := range sensorRules {
		ruleMap[rule.ID] = rule
	}
	
	allRules := make([]*models.Rule, 0, len(ruleMap))
	for _, rule := range ruleMap {
		allRules = append(allRules, rule)
	}
	
	// 调试日志：显示找到的规则数量
	if len(allRules) > 0 {
		fmt.Printf("[RULE] [%s] Checking rules: device=%s, sensor=%s, value=%.2f, candidate_rules=%d\n", 
			time.Now().Format("2006-01-02 15:04:05"), data.DeviceID, data.SensorID, data.Value, len(allRules))
	}
	
	// 匹配规则
	for _, rule := range allRules {
		fmt.Printf("[RULE] [%s] Checking rule: id=%s, name=%s, device=%s, sensor=%s, enabled=%v\n", 
			time.Now().Format("2006-01-02 15:04:05"), rule.ID, rule.Name, rule.DeviceID, rule.SensorID, rule.Enabled)
		
		if !rule.Enabled {
			fmt.Printf("[RULE] [%s] Rule disabled: id=%s\n", 
				time.Now().Format("2006-01-02 15:04:05"), rule.ID)
			continue
		}
		
		// 检查设备ID
		if rule.DeviceID != data.DeviceID {
			fmt.Printf("[RULE] [%s] Device ID mismatch: rule_device=%s, data_device=%s\n", 
				time.Now().Format("2006-01-02 15:04:05"), rule.DeviceID, data.DeviceID)
			continue
		}
		
		// 检查传感器ID（如果规则指定了传感器ID）
		if rule.SensorID != "" && rule.SensorID != data.SensorID {
			fmt.Printf("[RULE] [%s] Sensor ID mismatch: rule_sensor=%s, data_sensor=%s\n", 
				time.Now().Format("2006-01-02 15:04:05"), rule.SensorID, data.SensorID)
			continue
		}
		
		// 执行匹配函数
		matched := rule.Compiled.MatchFunc(data)
		fmt.Printf("[RULE] [%s] Rule evaluation: id=%s, condition=%s, value=%.2f, matched=%v\n", 
			time.Now().Format("2006-01-02 15:04:05"), rule.ID, rule.Condition, data.Value, matched)
		
		if matched {
			matchedRules = append(matchedRules, rule)
		}
	}
	
	return matchedRules
}

