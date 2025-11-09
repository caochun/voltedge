package alert

import (
	"fmt"
	"sync"
	"time"

	"github.com/voltedge/scada/internal/storage"
	"github.com/voltedge/scada/pkg/models"
)

// AlertSink 告警Sink
type AlertSink struct {
	storage    *storage.MemoryStorage
	notifier   Notifier
	in         chan interface{}
	done       chan struct{}
	activeAlerts sync.Map // key: device_id:rule_id, value: *models.Alert
}

// Notifier 通知接口（预留）
type Notifier interface {
	Notify(alert *models.Alert) error
}

// NewAlertSink 创建告警Sink
func NewAlertSink(storage *storage.MemoryStorage, notifier Notifier) *AlertSink {
	return &AlertSink{
		storage:  storage,
		notifier: notifier,
		in:       make(chan interface{}),
		done:     make(chan struct{}),
	}
}

// In 实现Sink接口
func (s *AlertSink) In() chan<- interface{} {
	return s.in
}

// run 运行告警处理
func (s *AlertSink) run() {
	defer close(s.done)
	for elem := range s.in {
		alert, ok := elem.(*models.Alert)
		if !ok {
			continue
		}
		
		// 保存告警
		s.storage.SaveAlert(alert)
		
		// 去重：相同设备相同规则的告警，如果已经存在活跃告警，则跳过
		key := alert.DeviceID + ":" + alert.RuleID
		if existing, exists := s.activeAlerts.Load(key); exists {
			existingAlert := existing.(*models.Alert)
			// 如果告警已存在且状态相同，跳过
			if existingAlert.Status == alert.Status {
				fmt.Printf("[ALERT] [%s] Duplicate alert skipped: device=%s, rule=%s\n", 
					time.Now().Format("2006-01-02 15:04:05"), alert.DeviceID, alert.RuleID)
				continue
			}
		}
		
		// 保存活跃告警
		s.activeAlerts.Store(key, alert)
		
		fmt.Printf("[STORAGE] [%s] Alert saved: id=%s, device=%s, level=%s, status=%s\n", 
			time.Now().Format("2006-01-02 15:04:05"), alert.ID, alert.DeviceID, alert.Level, alert.Status)
		
		// 发送通知（如果实现了Notifier接口）
		if s.notifier != nil {
			go func(a *models.Alert) {
				_ = s.notifier.Notify(a)
			}(alert)
		}
	}
}

// AwaitCompletion 等待完成
func (s *AlertSink) AwaitCompletion() {
	<-s.done
}

// Start 启动Sink
func (s *AlertSink) Start() {
	go s.run()
}

// Close 关闭Sink
func (s *AlertSink) Close() error {
	close(s.in)
	return nil
}

