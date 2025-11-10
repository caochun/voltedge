# Voltedge SCADA

Voltedge 是针对变压器的轻量级 SCADA 原型，负责接收现场采集单元上传的高频传感帧，完成拆帧、规则匹配与事件存储。系统采用 Go 构建，并以 `go-streams` 为核心实现流式处理。

## 功能概览
- **TCP 帧接入**：实现握手、扇区同步、CRC 校验等完整协议流程（详见 `docs/data_transfer_protocol.md`）。
- **帧组装与解析**：通过 `FrameAssemblerFlow` 将 3 个 1040B 帧还原为 1 秒的 600 条传感器采样。
- **规则引擎**：支持瞬时（instant）、持续（duration）、重复（count）三种规则类型，DSL 表达式在加载时编译为 Go 函数，运行时零开销匹配。
- **事件生成**：规则命中后生成携带上下文的事件对象，并写入内存存储，可供后续可视化或告警模块使用。
- **内存存储与日志**：保留最近传感器历史、事件记录，并在各个阶段输出结构化日志。

## 代码结构
```
.
├── cmd/
│   └── server/              # 服务入口，组装整个流式管道
├── internal/
│   ├── adapter/             # TCPSource 等数据源
│   ├── pipeline/            # FrameAssemblerFlow，负责拆帧出 SensorData
│   ├── rule/                # 规则加载、编译、匹配
│   ├── event/               # 事件生成
│   └── storage/             # 内存存储（SensorData/Events）
├── pkg/
│   └── models/              # 公共数据结构
├── config/                  # 规则配置示例与默认规则
└── docs/                    # 协议说明等文档
```

## 快速启动
### 1. 准备依赖
```bash
go mod download
```

### 2. 配置规则
编辑 `config/rules.yaml`，示例可参考 `config/rules.example.yaml`。

### 3. 启动服务
```bash
go run cmd/server/main.go \
  -tcp-host=0.0.0.0 \
  -tcp-port=4000 \
  -rules=config/rules.yaml
```
服务启动后会监听指定 TCP 端口，等待采集单元问询并上传帧。

### 4. 上传测试帧
请参照 `docs/data_transfer_protocol.md` 构造 1040B 帧并通过 TCP 发送。例如可使用脚本按协议生成帧，再通过 `nc` 或自定义客户端发送。注意遵循问询/ACK 流程以保持扇区同步。

## 规则 DSL 与类型
规则以 YAML 描述，`condition` 字段使用 DSL 表达式，当前支持：
- 比较运算：`>`, `<`, `>=`, `<=`, `==`, `!=`
- 逻辑运算：`AND`, `OR`, `NOT`
- 括号用于调整优先级：`(value > 80) AND (value < 100)`

示例：
```yaml
rules:
  - id: "rule_temp_warning"
    name: "温度瞬时过高事件"
    type: "instant"
    device_id: "transformer-001"
    sensor_id: "sensor_1"
    condition: "value > 85"
    priority: 10
    enabled: true

  - id: "rule_temp_sustained"
    name: "温度持续过高事件"
    type: "duration"
    duration: "30s"
    device_id: "transformer-001"
    sensor_id: "sensor_1"
    condition: "value > 90"
    priority: 15
    enabled: true

  - id: "rule_voltage_repeat"
    name: "电压异常频繁事件"
    type: "count"
    threshold: 3
    window: "5m"
    device_id: "transformer-001"
    sensor_id: "sensor_2"
    condition: "value > 220 OR value < 200"
    priority: 20
    enabled: true
```

### 规则类型说明
| 类型       | 触发策略                                                                   |
|------------|----------------------------------------------------------------------------|
| `instant`  | 单次采样满足条件即触发。                                                   |
| `duration` | 条件持续满足 `duration` 指定的时长后触发一次；条件恢复时重置计时与状态。 |
| `count`    | 在 `window` 时间窗内命中次数达到 `threshold` 时触发，再次触发前需降到阈值以下。 |

匹配成功后，规则匹配模块会输出 `RuleMatchResult`，其中 `Metadata` 包含 `match_type`、持续时长或命中次数等上下文，`EventFlow` 会将其写入事件的 metadata 中。

## 数据处理管道
```
TCPSource ──→ FrameAssemblerFlow ──→ RuleFlow ──→ EventFlow ──→ EventSink
                    │                             │
                    └─────────────→ DataSink ─────┘
```
1. **TCPSource**：负责问询/响应、接收 1040B 帧，校验 CRC 并返回扇区 ACK。
2. **FrameAssemblerFlow**：合并 3 帧的 1024B 载荷，生成 1 秒内的 600 条 `SensorData`。
3. **RuleFlow**：调用规则引擎判定是否命中，维护持续/计数状态。
4. **EventFlow**：生成带有规则上下文的事件对象。
5. **EventSink / DataSink**：分别存储事件与传感器历史，并更新设备在线状态。

## 开发提示
- 规则 DSL 在 `internal/rule/compiler.go` 内编译为 Go 闭包，确保 runtime 性能。
- `internal/rule/engine_test.go` 提供三类规则的参考单元测试，可据此扩展。
- 目前仅提供内存存储，生产部署可在 `internal/storage` 替换为数据库实现。
- 若需添加新的规则类型或聚合逻辑，可在 `Engine.evaluateRule` 中扩展并补充状态管理。

## License
MIT

