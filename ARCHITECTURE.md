# 代码架构说明

## 整体架构

本系统采用**流式处理架构**，基于 `go-streams` 库构建，实现了从数据采集到事件生成的完整处理管道。

### 核心设计理念

1. **流式处理**：数据在管道中流动，每个环节处理并传递给下一个环节
2. **组件化设计**：每个功能模块独立，易于测试和维护
3. **声明式管道**：通过 `Via()` 和 `To()` 方法构建处理流程
4. **异步处理**：所有处理都在独立的goroutine中执行，提高并发性能

## 项目结构

```
voltedge/
├── cmd/                    # 可执行程序
│   └── server/            # SCADA服务器主程序
├── internal/              # 内部实现（不对外暴露）
│   ├── adapter/          # 协议适配器（TCP）
│   ├── rule/             # 规则引擎（DSL编译和执行）
│   ├── event/            # 事件处理
│   └── storage/          # 内存存储
├── pkg/                   # 公共包（可被外部使用）
│   └── models/           # 数据模型定义
└── config/                # 配置文件
```

## 核心组件详解

### 1. 数据模型 (pkg/models/)

#### SensorData - 传感器数据
```go
type SensorData struct {
    DeviceID   string            // 设备ID
    SensorID   string            // 传感器ID
    Value      float64           // 传感器数值
    Timestamp  time.Time         // 时间戳
    Metadata   map[string]string // 元数据
    RawData    []byte            // 原始二进制数据
}
```
- **用途**：表示解析后的单个传感器数据点
- **流转**：在解析器 → 规则引擎 → 存储之间传递

#### Rule - 规则定义
```go
type Rule struct {
    ID        string           // 规则ID
    Name      string           // 规则名称
    DeviceID  string           // 设备ID
    SensorID  string           // 传感器ID（可选）
    Condition string           // DSL条件表达式
    Type      string           // 规则类型：instant/duration/count
    Duration  string           // 持续规则阈值，例如 "30s"
    Threshold int              // 计数规则阈值
    Window    string           // 计数规则窗口，例如 "5m"
    Enabled   bool             // 是否启用
    Priority  int              // 优先级
    Compiled  CompiledRule     // 编译后的规则（运行时使用）
}
```
- **用途**：定义规则配置，支持瞬时、持续和重复三类匹配方式
- **编译**：DSL 表达式在加载时编译为 Go 函数，运行时零开销执行

#### Event - 事件
```go
type Event struct {
    ID          string    // 事件ID
    DeviceID    string    // 设备ID
    SensorID    string    // 传感器ID
    RuleID      string    // 触发的规则ID
    RuleName    string    // 规则名称
    EventType   string    // 事件类型（threshold/trend/combination）
    Value       float64   // 触发时的数值
    Condition   string    // 触发的条件
    Timestamp   time.Time // 时间戳
}
```
- **用途**：记录规则匹配成功的事件

### 2. 协议适配器 (internal/adapter/)

#### TCPSource - TCP数据源
```go
type TCPSource struct {
    addr        string
    out         chan interface{}
    listener    net.Listener
    sectorState *sectorState
    readTimeout time.Duration
}
```

**工作流程**：
1. 监听指定地址端口，等待设备连接
2. 按协议接收 1040B 帧，并解析 `SamplingFrame`
3. 校验帧头、帧尾、CRC，维护设备扇区同步
4. 对合法帧立即返回 `扇区号+1` 的确认
5. 将解析后的帧发送到下游 `FrameAssemblerFlow`

**容错处理**：
- 帧超时、CRC 失败、扇区乱序都会被记录并返回期望扇区
- 支持设备重启（扇区号归零）与重复帧的去重处理

### 3. 规则引擎 (internal/rule/)

#### Engine - 规则引擎
```go
type Engine struct {
    rules       map[string]*Rule      // 所有规则（按ID索引）
    deviceRules map[string][]*Rule    // 设备规则（按device_id索引）
    sensorRules map[string][]*Rule    // 传感器规则（按device_id:sensor_id索引）
    compiler    *Compiler
}
```

**规则索引策略**：
- **设备规则**：所有规则都按 `device_id` 索引
- **传感器规则**：有 `sensor_id` 的规则额外按 `device_id:sensor_id` 索引
- **快速查找**：匹配时先查找设备规则，再查找传感器规则，合并去重

**规则匹配流程**：
1. 根据 `device_id` 查找设备规则
2. 根据 `device_id:sensor_id` 查找传感器规则
3. 合并规则并去重
4. 执行编译后的匹配函数，得到条件是否满足
5. 根据规则类型更新状态并判定是否触发：
   - `instant`：条件成立即触发
   - `duration`：记录首次满足时间，持续达到 `duration` 后触发一次，条件恢复时重置
   - `count`：在 `window` 内累计满足次数，达到 `threshold` 时触发，再次触发前需让计数回落

#### Compiler - 规则编译器
```go
type Compiler struct{}
```

**DSL语法支持**：
- **比较运算符**：`>`, `<`, `>=`, `<=`, `==`, `!=`
- **逻辑运算符**：`AND`, `OR`, `NOT`
- **括号**：支持括号改变优先级

**编译过程**：
1. 解析DSL表达式为AST（抽象语法树）
2. 生成Go函数，直接执行比较和逻辑运算
3. 返回编译后的规则（包含匹配函数）

**表达式示例**：
- `value > 85` → 编译为：`func(data) bool { return data.Value > 85 }`
- `value > 80 AND value < 100` → 编译为逻辑表达式
- `value > 220 OR value < 200` → 编译为逻辑表达式

#### RuleFlow - 规则匹配Flow
```go
type RuleFlow struct {
    engine *Engine
    in     chan interface{}  // 输入通道（接收SensorData）
    out    chan interface{}  // 输出通道（发送RuleMatchResult）
}
```

**工作流程**：
1. 从输入通道接收 `SensorData`
2. 调用规则引擎的 `MatchRules()` 方法
3. 为每个匹配的规则生成 `RuleMatchResult`
4. 发送到输出通道

### 4. 事件处理 (internal/event/)

#### EventFlow - 事件生成Flow
```go
type EventFlow struct {
    in  chan interface{}  // 输入通道（接收RuleMatchResult）
    out chan interface{}  // 输出通道（发送Event）
}
```

**工作流程**：
1. 从输入通道接收 `RuleMatchResult`
2. 生成 `Event` 对象：
   - 生成唯一ID
   - 复制传感器数据信息
   - 复制规则信息
   - 确定事件类型（threshold/trend/combination）
   - 将规则上下文写入元数据（持续时长、次数等）
3. 发送到输出通道

### 5. 存储 (internal/storage/)

#### MemoryStorage - 内存存储
```go
type MemoryStorage struct {
    deviceStatuses    map[string]*DeviceStatus
    sensorDataHistory map[string][]*SensorData  // key: device_id:sensor_id
    events            []*Event
    maxHistorySize    int
}
```

**数据结构**：
- **设备状态**：按 `device_id` 索引，记录在线状态和最新数据
- **传感器历史**：按 `device_id:sensor_id` 索引，保留最近N条数据
- **事件记录**：按时间顺序存储

**线程安全**：
- 使用 `sync.RWMutex` 保护所有读写操作
- 支持并发访问

#### DataSink - 数据存储Sink
**功能**：
- 保存传感器数据到历史记录
- 更新设备状态（在线状态、最新数据）

#### EventSink - 事件存储Sink
**功能**：
- 保存事件记录

## 处理流程

### 完整数据流

```
TCP数据帧
    ↓
[TCP Source]
    ↓
SamplingFrame
    ↓
[FrameAssembler Flow]
    ↓
SensorData (多个)
    ↓
[Rule Flow] ──→ 匹配规则 ──→ RuleMatchResult
    ↓
[Event Flow] ──→ 生成事件 ──→ Event
    ↓
[Event Sink] ──→ 存储事件
```

### 并行处理流

```
FrameAssembler Flow
    ├─→ [Rule Flow] ──→ [Event Flow] ──→ [Event Sink]
    └─→ [Data Sink] (并行存储数据)
```

### 主程序流程 (cmd/server/main.go)

```go
1. 解析命令行参数
2. 创建内存存储
3. 加载规则配置（YAML）
4. 创建规则引擎并加载规则
5. 创建处理管道：
   - FrameAssemblerFlow（帧组装）
   - RuleFlow（规则匹配）
   - EventFlow（事件生成）
   - DataSink、EventSink（存储）
6. 构建处理管道：
   - 主流程：FrameAssembler → Rule → Event → EventSink
   - 并行流程：FrameAssembler → DataSink（数据存储）
7. 创建TCP数据源并连接到帧组装流
8. 启动服务器，等待中断信号
```

## 关键设计模式

### 1. 流式处理模式（Pipeline Pattern）

使用 `go-streams` 库实现流式处理：
- **Source**：数据源（TCP 帧）
- **Flow**：处理单元（解析、规则匹配、事件生成）
- **Sink**：数据终点（存储）

**优势**：
- 声明式编程，代码清晰
- 自动处理背压（backpressure）
- 支持错误流处理
- 易于扩展和组合

### 2. 策略模式（Strategy Pattern）

**解析器策略**：
- `Parser` 接口定义了解析方法
- `BinaryParser`、`JSONParser`、`SmartParser` 实现不同策略
- 可以轻松切换或添加新的解析器

### 3. 编译模式（Compilation Pattern）

**规则编译**：
- DSL表达式在加载时编译为Go函数
- 运行时直接执行函数，零开销
- 比解释执行快得多

### 4. 观察者模式（Observer Pattern）

**规则匹配**：
- 传感器数据作为事件
- 规则引擎作为观察者
- 匹配成功后触发事件

## 性能优化

### 1. 规则预编译
- DSL表达式在启动时编译为Go函数
- 运行时直接执行，无需解释

### 2. 规则索引
- 按设备和传感器索引规则
- 快速定位相关规则，避免遍历所有规则

### 3. 异步处理
- 所有Flow在独立的goroutine中运行
- 数据通过channel传递，非阻塞

### 4. 并行处理
- 数据存储和事件存储并行进行
- 不阻塞主处理流程

### 5. 内存管理
- 使用固定大小的历史数据窗口
- 自动清理旧数据，防止内存溢出

## 扩展点

### 1. 解析器扩展
- 实现 `Parser` 接口
- 添加到 `SmartParser` 中

### 2. 存储扩展
- 实现数据库存储接口
- 替换内存存储

### 3. 规则扩展
- 扩展DSL语法（如趋势计算、时间窗口）
- 添加新的表达式类型

## 日志输出

系统在关键位置输出日志，格式为：
```
[模块] [时间] 操作描述: 关键信息
```

**日志模块**：
- `[TCP]`：TCP帧接收
- `[PARSER]`：数据解析
- `[RULE]`：规则匹配
- `[EVENT]`：事件生成
- `[STORAGE]`：数据存储

## 总结

本系统采用流式处理架构，实现了：
1. **数据采集**：支持TCP帧协议
2. **数据解析**：自动识别二进制和JSON格式
3. **规则匹配**：DSL规则引擎，预编译执行
4. **事件处理**：规则匹配后生成事件
5. **数据存储**：内存存储（可扩展为数据库）

整个系统设计清晰，易于扩展和维护。

