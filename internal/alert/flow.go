package alert

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/reugn/go-streams"
	"github.com/voltedge/scada/pkg/models"
)

// AlertFlow 告警生成Flow
type AlertFlow struct {
	in  chan interface{}
	out chan interface{}
}

// NewAlertFlow 创建告警生成Flow
func NewAlertFlow() *AlertFlow {
	return &AlertFlow{
		in:  make(chan interface{}),
		out: make(chan interface{}),
	}
}

// Via 实现Flow接口
func (f *AlertFlow) Via(flow streams.Flow) streams.Flow {
	go f.run()
	
	// 将告警生成的输出连接到下一个Flow的输入
	go func() {
		for elem := range f.out {
			flow.In() <- elem
		}
		close(flow.In())
	}()
	
	return flow
}

// To 实现Flow接口
func (f *AlertFlow) To(sink streams.Sink) {
	go f.run()
	
	go func() {
		for elem := range f.out {
			sink.In() <- elem
		}
		close(sink.In())
	}()
}

// In 实现Flow接口
func (f *AlertFlow) In() chan<- interface{} {
	return f.in
}

// Out 实现Flow接口
func (f *AlertFlow) Out() <-chan interface{} {
	return f.out
}

// run 运行告警生成
func (f *AlertFlow) run() {
	defer close(f.out)
	
	for elem := range f.in {
		event, ok := elem.(*models.Event)
		if !ok {
			fmt.Printf("[ALERT] [%s] Invalid event type: %T\n", 
				time.Now().Format("2006-01-02 15:04:05"), elem)
			continue
		}
		
		fmt.Printf("[ALERT] [%s] Processing event: id=%s, device=%s, rule=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), event.ID, event.DeviceID, event.RuleName)
		
		// 生成告警
		alert := &models.Alert{
			ID:        uuid.New().String(),
			DeviceID:  event.DeviceID,
			SensorID:  event.SensorID,
			EventID:   event.ID,
			RuleID:    event.RuleID,
			RuleName:  event.RuleName,
			Level:     f.determineAlertLevel(event),
			Message:   f.generateAlertMessage(event),
			Status:    "active",
			CreatedAt: time.Now(),
			Metadata:  make(map[string]string),
		}
		
		// 复制元数据
		if event.Metadata != nil {
			for k, v := range event.Metadata {
				alert.Metadata[k] = v
			}
		}
		
		fmt.Printf("[ALERT] [%s] Alert generated: id=%s, device=%s, sensor=%s, level=%s, message=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), alert.ID, alert.DeviceID, alert.SensorID, 
			alert.Level, alert.Message)
		
		f.out <- alert
	}
}

// determineAlertLevel 确定告警级别
func (f *AlertFlow) determineAlertLevel(event *models.Event) string {
	// 从事件元数据中获取规则ID，然后查找规则获取告警级别
	// 这里简化处理，从事件中获取（需要在事件生成时传递规则信息）
	// 暂时返回默认级别
	if level, ok := event.Metadata["alert_level"]; ok {
		return level
	}
	return "warning"
}

// generateAlertMessage 生成告警消息
func (f *AlertFlow) generateAlertMessage(event *models.Event) string {
	// 从事件元数据中获取告警消息
	if msg, ok := event.Metadata["alert_message"]; ok {
		return msg
	}
	// 默认消息
	return fmt.Sprintf("设备 %s 传感器 %s 触发规则 %s: %s", 
		event.DeviceID, event.SensorID, event.RuleName, event.Condition)
}

