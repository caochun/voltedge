package rule

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/voltedge/scada/pkg/models"
)

// Compiler 规则编译器
type Compiler struct{}

// NewCompiler 创建编译器
func NewCompiler() *Compiler {
	return &Compiler{}
}

// Compile 编译规则
func (c *Compiler) Compile(rule *models.Rule) (models.CompiledRule, error) {
	// 解析条件表达式
	matchFunc, err := c.compileCondition(rule.Condition)
	if err != nil {
		return models.CompiledRule{}, fmt.Errorf("failed to compile condition: %w", err)
	}
	
	return models.CompiledRule{
		MatchFunc:     matchFunc,
		ConditionDesc: rule.Condition,
	}, nil
}

// compileCondition 编译条件表达式
// 支持的语法：
// - value > 85
// - value < 10
// - value >= 100
// - value <= 0
// - value == 50
// - value != 0
// - value > 80 AND value < 100
// - value > 80 OR value < 10
// - NOT value > 100
// - (value > 80) AND (value < 100)
func (c *Compiler) compileCondition(condition string) (func(*models.SensorData) bool, error) {
	condition = strings.TrimSpace(condition)
	
	// 解析表达式
	expr, err := c.parseExpression(condition)
	if err != nil {
		return nil, err
	}
	
	// 生成匹配函数
	return func(data *models.SensorData) bool {
		return expr.Evaluate(data)
	}, nil
}

// Expression 表达式接口
type Expression interface {
	Evaluate(data *models.SensorData) bool
}

// ComparisonExpr 比较表达式
type ComparisonExpr struct {
	Operator string // >, <, >=, <=, ==, !=
	Value    float64
}

func (e *ComparisonExpr) Evaluate(data *models.SensorData) bool {
	switch e.Operator {
	case ">":
		return data.Value > e.Value
	case "<":
		return data.Value < e.Value
	case ">=":
		return data.Value >= e.Value
	case "<=":
		return data.Value <= e.Value
	case "==":
		return data.Value == e.Value
	case "!=":
		return data.Value != e.Value
	default:
		return false
	}
}

// LogicalExpr 逻辑表达式
type LogicalExpr struct {
	Operator string // AND, OR, NOT
	Left     Expression
	Right    Expression
}

func (e *LogicalExpr) Evaluate(data *models.SensorData) bool {
	switch e.Operator {
	case "AND":
		return e.Left.Evaluate(data) && e.Right.Evaluate(data)
	case "OR":
		return e.Left.Evaluate(data) || e.Right.Evaluate(data)
	case "NOT":
		return !e.Left.Evaluate(data)
	default:
		return false
	}
}

// parseExpression 解析表达式
func (c *Compiler) parseExpression(expr string) (Expression, error) {
	expr = strings.TrimSpace(expr)
	
	// 处理括号
	if strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") {
		expr = expr[1 : len(expr)-1]
		expr = strings.TrimSpace(expr)
	}
	
	// 解析逻辑运算符（优先级：NOT > AND > OR）
	if strings.Contains(expr, " OR ") {
		return c.parseLogicalOp(expr, "OR")
	}
	if strings.Contains(expr, " AND ") {
		return c.parseLogicalOp(expr, "AND")
	}
	if strings.HasPrefix(expr, "NOT ") {
		return c.parseNotOp(expr)
	}
	
	// 解析比较运算符
	return c.parseComparison(expr)
}

// parseLogicalOp 解析逻辑运算符
func (c *Compiler) parseLogicalOp(expr, op string) (Expression, error) {
	parts := strings.Split(expr, " "+op+" ")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid logical expression: %s", expr)
	}
	
	left, err := c.parseExpression(strings.TrimSpace(parts[0]))
	if err != nil {
		return nil, err
	}
	
	right, err := c.parseExpression(strings.TrimSpace(parts[1]))
	if err != nil {
		return nil, err
	}
	
	return &LogicalExpr{
		Operator: op,
		Left:     left,
		Right:    right,
	}, nil
}

// parseNotOp 解析NOT运算符
func (c *Compiler) parseNotOp(expr string) (Expression, error) {
	if !strings.HasPrefix(expr, "NOT ") {
		return nil, fmt.Errorf("invalid NOT expression: %s", expr)
	}
	
	subExpr := strings.TrimSpace(expr[4:])
	inner, err := c.parseExpression(subExpr)
	if err != nil {
		return nil, err
	}
	
	return &LogicalExpr{
		Operator: "NOT",
		Left:     inner,
		Right:    nil,
	}, nil
}

// parseComparison 解析比较表达式
func (c *Compiler) parseComparison(expr string) (Expression, error) {
	// 匹配模式：value operator number
	// 例如：value > 85, value <= 100
	pattern := regexp.MustCompile(`value\s*(>|>=|<|<=|==|!=)\s*(-?\d+\.?\d*)`)
	matches := pattern.FindStringSubmatch(expr)
	
	if len(matches) != 3 {
		return nil, fmt.Errorf("invalid comparison expression: %s", expr)
	}
	
	operator := matches[1]
	valueStr := matches[2]
	
	value, err := strconv.ParseFloat(valueStr, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid number: %s", valueStr)
	}
	
	return &ComparisonExpr{
		Operator: operator,
		Value:    value,
	}, nil
}

