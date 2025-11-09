# Voltedge SCADA

变压器SCADA系统，用于采集、处理和告警变压器传感器数据。

## 功能特性

- 支持HTTP和MQTT协议采集数据
- 二进制数据解析
- 基于DSL的规则引擎（YAML/JSON配置）
- 实时事件处理和告警
- 内存存储（开发阶段）
- 预留通知接口（WebSocket、邮件、短信等）

## 项目结构

```
.
├── cmd/
│   └── server/          # 主程序入口
├── internal/
│   ├── adapter/         # 协议适配器（HTTP、MQTT）
│   ├── parser/          # 数据解析器
│   ├── rule/            # 规则引擎（DSL）
│   ├── event/           # 事件处理
│   ├── alert/           # 告警处理
│   └── storage/         # 内存存储
├── pkg/
│   └── models/          # 数据模型
└── config/              # 配置文件示例
```

## 快速开始

### 1. 安装依赖

```bash
go mod download
```

### 2. 配置规则

编辑 `config/rules.yaml` 文件，定义你的规则。参考 `config/rules.example.yaml` 和 `config/rules.example.json`。

### 3. 运行服务

```bash
go run cmd/server/main.go
```

### 4. 命令行参数

```bash
go run cmd/server/main.go \
  -http-port=8080 \
  -http-path=/api/v1/data \
  -mqtt-broker=localhost \
  -mqtt-port=1883 \
  -mqtt-topic=scada/data \
  -mqtt-client-id=scada-server \
  -rules=config/rules.yaml
```

## 数据格式

### HTTP接口

**POST** `/api/v1/data`

**请求格式（JSON）**：
```json
{
  "device_id": "transformer-001",
  "data": [二进制数据]
}
```

**批量数据包**：
```json
{
  "device_id": "transformer-001",
  "packets": [
    [二进制数据1],
    [二进制数据2]
  ]
}
```

### MQTT接口

**Topic**: `scada/data` (可配置)

**消息格式**：与HTTP接口相同

## 规则DSL

规则使用YAML或JSON格式配置，支持以下DSL语法：

### 基础比较运算符

- `value > 85` - 大于
- `value < 10` - 小于
- `value >= 100` - 大于等于
- `value <= 0` - 小于等于
- `value == 50` - 等于
- `value != 0` - 不等于

### 逻辑运算符

- `value > 80 AND value < 100` - 逻辑与
- `value > 80 OR value < 10` - 逻辑或
- `NOT value > 100` - 逻辑非
- `(value > 80) AND (value < 100)` - 括号改变优先级

### 规则配置示例

```yaml
rules:
  - id: "rule_001"
    name: "温度过高告警"
    device_id: "transformer-001"
    sensor_id: "temperature"
    condition: "value > 85"
    enabled: true
    priority: 10
    action:
      alert:
        level: "warning"
        message: "温度超过85度"
```

## 架构说明

系统采用流式处理架构，基于 `go-streams` 库构建：

```
数据采集 (HTTP/MQTT)
    ↓
数据解析 (二进制 → 结构化)
    ↓
规则匹配 (DSL规则引擎)
    ↓
事件生成
    ↓
告警生成
    ↓
告警存储 + 通知（预留接口）
```

## 开发说明

- **数据存储**：当前使用内存存储，后续可扩展为数据库
- **通知接口**：预留 `Notifier` 接口，可扩展WebSocket、邮件、短信等
- **规则热更新**：当前不支持，需要重启服务
- **Dashboard**：暂未实现，后续可添加

## 性能优化

- 支持批量数据处理
- 规则预编译，零开销执行
- 异步存储和通知
- 内存对象池（可扩展）

## License

MIT

