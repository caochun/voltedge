package rule

import (
	"fmt"
	"time"

	"github.com/reugn/go-streams"
	"github.com/voltedge/scada/pkg/models"
)

// RuleFlow 规则匹配Flow
type RuleFlow struct {
	engine *Engine
	in     chan interface{}
	out    chan interface{}
}

// NewRuleFlow 创建规则匹配Flow
func NewRuleFlow(engine *Engine) *RuleFlow {
	return &RuleFlow{
		engine: engine,
		in:     make(chan interface{}),
		out:    make(chan interface{}),
	}
}

// Via 实现Flow接口
func (f *RuleFlow) Via(flow streams.Flow) streams.Flow {
	go f.run()

	// 将规则匹配的输出连接到下一个Flow的输入
	go func() {
		for elem := range f.out {
			flow.In() <- elem
		}
		close(flow.In())
	}()

	return flow
}

// To 实现Flow接口
func (f *RuleFlow) To(sink streams.Sink) {
	go f.run()

	go func() {
		for elem := range f.out {
			sink.In() <- elem
		}
		close(sink.In())
	}()
}

// In 实现Flow接口
func (f *RuleFlow) In() chan<- interface{} {
	return f.in
}

// Out 实现Flow接口
func (f *RuleFlow) Out() <-chan interface{} {
	return f.out
}

// run 运行规则匹配
func (f *RuleFlow) run() {
	defer close(f.out)

	for elem := range f.in {
		sensorData, ok := elem.(*models.SensorData)
		if !ok {
			continue
		}

		// 匹配规则
		matchedRules := f.engine.MatchRules(sensorData)

		if len(matchedRules) > 0 {
			fmt.Printf("[RULE] [%s] Rule matched: device=%s, sensor=%s, value=%.2f, matched_rules=%d\n",
				time.Now().Format("2006-01-02 15:04:05"), sensorData.DeviceID, sensorData.SensorID,
				sensorData.Value, len(matchedRules))
		}

		for _, match := range matchedRules {
			fmt.Printf("[RULE] [%s] Matched rule: id=%s, name=%s, condition=%s\n",
				time.Now().Format("2006-01-02 15:04:05"), match.Rule.ID, match.Rule.Name, match.Rule.Condition)
			result := &RuleMatchResult{
				SensorData: sensorData,
				Rule:       match.Rule,
				Metadata:   match.Metadata,
			}
			f.out <- result
		}
	}
}

// RuleMatchResult 规则匹配结果
type RuleMatchResult struct {
	SensorData *models.SensorData
	Rule       *models.Rule
	Metadata   map[string]string
}
