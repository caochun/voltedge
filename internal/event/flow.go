package event

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/reugn/go-streams"
	"github.com/voltedge/scada/internal/rule"
	"github.com/voltedge/scada/pkg/models"
)

// EventFlow 事件生成Flow
type EventFlow struct {
	in  chan interface{}
	out chan interface{}
}

// NewEventFlow 创建事件生成Flow
func NewEventFlow() *EventFlow {
	return &EventFlow{
		in:  make(chan interface{}),
		out: make(chan interface{}),
	}
}

// Via 实现Flow接口
func (f *EventFlow) Via(flow streams.Flow) streams.Flow {
	// 启动事件生成goroutine
	go f.run()
	
	// 将事件生成的输出连接到下一个Flow的输入
	go func() {
		for elem := range f.out {
			flow.In() <- elem
		}
		close(flow.In())
	}()
	
	return flow
}

// To 实现Flow接口
func (f *EventFlow) To(sink streams.Sink) {
	go f.run()
	
	go func() {
		for elem := range f.out {
			sink.In() <- elem
		}
		close(sink.In())
	}()
}

// In 实现Flow接口
func (f *EventFlow) In() chan<- interface{} {
	return f.in
}

// Out 实现Flow接口
func (f *EventFlow) Out() <-chan interface{} {
	return f.out
}

// run 运行事件生成
func (f *EventFlow) run() {
	defer close(f.out)
	
	for elem := range f.in {
		matchResult, ok := elem.(*rule.RuleMatchResult)
		if !ok {
			continue
		}
		
		// 生成事件
		event := &models.Event{
			ID:        uuid.New().String(),
			DeviceID:  matchResult.SensorData.DeviceID,
			SensorID:  matchResult.SensorData.SensorID,
			RuleID:    matchResult.Rule.ID,
			RuleName:  matchResult.Rule.Name,
			EventType: f.determineEventType(matchResult.Rule.Condition),
			Value:     matchResult.SensorData.Value,
			Condition: matchResult.Rule.Compiled.ConditionDesc,
			Timestamp: time.Now(),
			Metadata:  make(map[string]string),
		}
		
		// 复制元数据
		if matchResult.SensorData.Metadata != nil {
			for k, v := range matchResult.SensorData.Metadata {
				event.Metadata[k] = v
			}
		}
		
		// 添加规则配置的告警信息到元数据
		if matchResult.Rule.Action.Alert.Level != "" {
			event.Metadata["alert_level"] = matchResult.Rule.Action.Alert.Level
		}
		if matchResult.Rule.Action.Alert.Message != "" {
			event.Metadata["alert_message"] = matchResult.Rule.Action.Alert.Message
		}
		
		fmt.Printf("[EVENT] [%s] Event generated: id=%s, device=%s, sensor=%s, rule=%s, type=%s, value=%.2f\n", 
			time.Now().Format("2006-01-02 15:04:05"), event.ID, event.DeviceID, event.SensorID, 
			event.RuleName, event.EventType, event.Value)
		
		f.out <- event
	}
}

// determineEventType 确定事件类型
func (f *EventFlow) determineEventType(condition string) string {
	// 简单判断：根据条件表达式判断事件类型
	// 可以扩展为更复杂的判断逻辑
	if strings.Contains(condition, " AND ") || strings.Contains(condition, " OR ") {
		return "combination"
	}
	if strings.Contains(condition, "trend") {
		return "trend"
	}
	return "threshold"
}
