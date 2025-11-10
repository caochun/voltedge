package rule

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/voltedge/scada/pkg/models"
)

// MatchResult 描述命中的规则及元数据信息。
type MatchResult struct {
	Rule     *models.Rule
	Metadata map[string]string
}

// Engine 规则引擎
type Engine struct {
	rules       map[string]*models.Rule   // key: rule_id
	deviceRules map[string][]*models.Rule // key: device_id
	sensorRules map[string][]*models.Rule // key: device_id:sensor_id
	state       map[string]*ruleState     // key: rule_id|device_id|sensor_id
	mu          sync.Mutex
	compiler    *Compiler
}

type ruleState struct {
	durationStart     time.Time
	durationTriggered bool
	occurrences       []time.Time
}

// NewEngine 创建规则引擎
func NewEngine() *Engine {
	return &Engine{
		rules:       make(map[string]*models.Rule),
		deviceRules: make(map[string][]*models.Rule),
		sensorRules: make(map[string][]*models.Rule),
		state:       make(map[string]*ruleState),
		compiler:    NewCompiler(),
	}
}

// LoadRules 加载规则
func (e *Engine) LoadRules(rules []models.Rule) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.rules = make(map[string]*models.Rule)
	e.deviceRules = make(map[string][]*models.Rule)
	e.sensorRules = make(map[string][]*models.Rule)
	e.state = make(map[string]*ruleState)

	for i := range rules {
		rule := &rules[i]
		fmt.Printf("[RULE] [%s] Loading rule: id=%s, name=%s, device=%s, sensor=%s\n",
			time.Now().Format("2006-01-02 15:04:05"), rule.ID, rule.Name, rule.DeviceID, rule.SensorID)
		if err := e.addRule(rule); err != nil {
			return fmt.Errorf("failed to add rule %s: %w", rule.ID, err)
		}
	}

	return nil
}

func (e *Engine) addRule(rule *models.Rule) error {
	ruleType := strings.ToLower(strings.TrimSpace(rule.Type))
	if ruleType == "" {
		ruleType = models.RuleTypeInstant
	}

	switch ruleType {
	case models.RuleTypeInstant:
		rule.Type = models.RuleTypeInstant
	case models.RuleTypeDuration:
		if rule.Duration == "" {
			return fmt.Errorf("duration rule %s missing duration", rule.ID)
		}
		dur, err := time.ParseDuration(rule.Duration)
		if err != nil || dur <= 0 {
			return fmt.Errorf("invalid duration for rule %s: %v", rule.ID, err)
		}
		rule.DurationValue = dur
		rule.Type = models.RuleTypeDuration
	case models.RuleTypeCount:
		if rule.Threshold <= 0 {
			return fmt.Errorf("count rule %s requires positive threshold", rule.ID)
		}
		if rule.Window == "" {
			return fmt.Errorf("count rule %s missing window", rule.ID)
		}
		window, err := time.ParseDuration(rule.Window)
		if err != nil || window <= 0 {
			return fmt.Errorf("invalid window for rule %s: %v", rule.ID, err)
		}
		rule.WindowValue = window
		rule.Type = models.RuleTypeCount
	default:
		return fmt.Errorf("unsupported rule type %q for rule %s", rule.Type, rule.ID)
	}

	compiled, err := e.compiler.Compile(rule)
	if err != nil {
		return fmt.Errorf("failed to compile rule: %w", err)
	}
	rule.Compiled = compiled

	e.rules[rule.ID] = rule

	deviceKey := rule.DeviceID
	e.deviceRules[deviceKey] = append(e.deviceRules[deviceKey], rule)

	if rule.SensorID != "" {
		sensorKey := deviceKey + ":" + rule.SensorID
		e.sensorRules[sensorKey] = append(e.sensorRules[sensorKey], rule)
		fmt.Printf("[RULE] [%s] Rule indexed: id=%s, device=%s, sensor=%s\n",
			time.Now().Format("2006-01-02 15:04:05"), rule.ID, rule.DeviceID, rule.SensorID)
	} else {
		fmt.Printf("[RULE] [%s] Rule indexed (no sensor): id=%s, device=%s\n",
			time.Now().Format("2006-01-02 15:04:05"), rule.ID, rule.DeviceID)
	}

	return nil
}

// MatchRules 根据传感器数据生成命中的规则列表和匹配元数据
func (e *Engine) MatchRules(data *models.SensorData) []MatchResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	var matches []MatchResult

	deviceCandidates := e.deviceRules[data.DeviceID]
	sensorKey := data.DeviceID + ":" + data.SensorID
	sensorCandidates := e.sensorRules[sensorKey]

	candidateMap := make(map[string]*models.Rule)
	for _, r := range deviceCandidates {
		candidateMap[r.ID] = r
	}
	for _, r := range sensorCandidates {
		candidateMap[r.ID] = r
	}

	for _, rule := range candidateMap {
		if !rule.Enabled {
			continue
		}
		if rule.DeviceID != data.DeviceID {
			continue
		}
		if rule.SensorID != "" && rule.SensorID != data.SensorID {
			continue
		}

		conditionMatched := rule.Compiled.MatchFunc(data)
		result, ok := e.evaluateRule(rule, data, conditionMatched)
		if ok {
			matches = append(matches, result)
		}
	}

	return matches
}

func (e *Engine) evaluateRule(rule *models.Rule, data *models.SensorData, conditionMatched bool) (MatchResult, bool) {
	switch rule.Type {
	case models.RuleTypeInstant:
		if !conditionMatched {
			return MatchResult{}, false
		}
		return MatchResult{
			Rule: rule,
			Metadata: map[string]string{
				"match_type": "instant",
			},
		}, true

	case models.RuleTypeDuration:
		ts := normalizeTimestamp(data.Timestamp)
		key := stateKey(rule, data)
		state := e.getState(key)

		if !conditionMatched {
			state.durationStart = time.Time{}
			state.durationTriggered = false
			return MatchResult{}, false
		}

		if state.durationStart.IsZero() {
			state.durationStart = ts
			state.durationTriggered = false
			return MatchResult{}, false
		}

		elapsed := ts.Sub(state.durationStart)
		if elapsed < rule.DurationValue {
			return MatchResult{}, false
		}

		if state.durationTriggered {
			// 已触发过本轮持续事件，等待条件恢复后再触发
			return MatchResult{}, false
		}

		state.durationTriggered = true
		return MatchResult{
			Rule: rule,
			Metadata: map[string]string{
				"match_type":          "duration",
				"duration":            rule.Duration,
				"duration_seconds":    fmt.Sprintf("%.0f", elapsed.Seconds()),
				"duration_started_at": state.durationStart.Format(time.RFC3339),
				"duration_trigger_at": ts.Format(time.RFC3339),
			},
		}, true

	case models.RuleTypeCount:
		ts := normalizeTimestamp(data.Timestamp)
		key := stateKey(rule, data)
		state := e.getState(key)

		pruneOccurrences(state, ts, rule.WindowValue)
		if !conditionMatched {
			return MatchResult{}, false
		}

		prior := len(state.occurrences)
		state.occurrences = append(state.occurrences, ts)
		if len(state.occurrences) >= rule.Threshold && prior < rule.Threshold {
			return MatchResult{
				Rule: rule,
				Metadata: map[string]string{
					"match_type":       "count",
					"threshold":        fmt.Sprintf("%d", rule.Threshold),
					"window":           rule.Window,
					"occurrence_count": fmt.Sprintf("%d", len(state.occurrences)),
					"last_occurrence":  ts.Format(time.RFC3339),
				},
			}, true
		}
		return MatchResult{}, false

	default:
		// 未知类型回退为瞬时规则
		if !conditionMatched {
			return MatchResult{}, false
		}
		return MatchResult{
			Rule: rule,
			Metadata: map[string]string{
				"match_type": "instant",
			},
		}, true
	}
}

func (e *Engine) getState(key string) *ruleState {
	if st, ok := e.state[key]; ok {
		return st
	}
	st := &ruleState{}
	e.state[key] = st
	return st
}

func stateKey(rule *models.Rule, data *models.SensorData) string {
	sensorID := data.SensorID
	if sensorID == "" {
		sensorID = "<any>"
	}
	return fmt.Sprintf("%s|%s|%s", rule.ID, data.DeviceID, sensorID)
}

func pruneOccurrences(state *ruleState, now time.Time, window time.Duration) {
	if window <= 0 || len(state.occurrences) == 0 {
		return
	}
	cutoff := now.Add(-window)
	idx := 0
	for _, ts := range state.occurrences {
		if ts.After(cutoff) {
			state.occurrences[idx] = ts
			idx++
		}
	}
	state.occurrences = state.occurrences[:idx]
	if len(state.occurrences) == 0 {
		state.durationTriggered = false
	}
}

func normalizeTimestamp(ts time.Time) time.Time {
	if ts.IsZero() {
		return time.Now()
	}
	return ts
}
