package rule

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/voltedge/scada/pkg/models"
	"gopkg.in/yaml.v3"
)

// Loader 规则加载器
type Loader struct{}

// NewLoader 创建规则加载器
func NewLoader() *Loader {
	return &Loader{}
}

// LoadFromYAML 从YAML文件加载规则
func (l *Loader) LoadFromYAML(filename string) ([]models.Rule, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	
	var config models.RuleConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse YAML: %w", err)
	}
	
	return config.Rules, nil
}

// LoadFromJSON 从JSON文件加载规则
func (l *Loader) LoadFromJSON(filename string) ([]models.Rule, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	
	var config models.RuleConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}
	
	return config.Rules, nil
}

// LoadFromYAMLString 从YAML字符串加载规则
func (l *Loader) LoadFromYAMLString(data string) ([]models.Rule, error) {
	var config models.RuleConfig
	if err := yaml.Unmarshal([]byte(data), &config); err != nil {
		return nil, fmt.Errorf("failed to parse YAML: %w", err)
	}
	
	return config.Rules, nil
}

// LoadFromJSONString 从JSON字符串加载规则
func (l *Loader) LoadFromJSONString(data string) ([]models.Rule, error) {
	var config models.RuleConfig
	if err := json.Unmarshal([]byte(data), &config); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}
	
	return config.Rules, nil
}

