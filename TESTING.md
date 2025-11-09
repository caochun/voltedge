# 测试指南

## 快速测试

### 1. 启动服务器

```bash
# 启动SCADA服务器
./bin/scada-server -rules=config/rules.yaml
```

服务器将在以下地址启动：
- HTTP接口: `http://localhost:8080/api/v1/data`
- MQTT客户端: `localhost:1883` (如果配置了MQTT broker)

### 2. 发送测试数据

在另一个终端运行测试客户端：

```bash
# 发送单个二进制数据包
./bin/test-client

# 发送JSON格式数据包
./bin/test-client -type=json

# 发送多个数据包
./bin/test-client -count=10 -interval=2s
```

### 3. 使用测试脚本（推荐）

```bash
# 运行完整测试（自动启动服务器并发送测试数据）
./scripts/test.sh
```

## 测试场景

### 场景1: 温度告警测试

发送温度85度的数据，应该触发"温度过高告警"（warning级别）：

```bash
# 启动服务器
./bin/scada-server -rules=config/rules.yaml &

# 发送测试数据
./bin/test-client -type=binary
```

预期结果：
- 温度传感器（sensor_1）值为85度
- 触发规则 rule_001（温度 > 85）
- 生成warning级别告警

### 场景2: 电压异常测试

修改测试客户端代码，发送电压220V以上的数据：

```go
// 在 cmd/test-client/main.go 中修改
value2 := uint64(225000) // 225V * 1000
```

预期结果：
- 电压传感器（sensor_2）值为225V
- 触发规则 rule_003（电压 > 220 OR 电压 < 200）
- 生成warning级别告警

### 场景3: 批量数据测试

```bash
# 发送10个数据包，间隔2秒
./bin/test-client -count=10 -interval=2s
```

### 场景4: JSON格式测试

```bash
# 发送JSON格式数据
./bin/test-client -type=json
```

## 数据格式说明

### 二进制格式

测试客户端发送的二进制数据格式：
- Header: 4字节（序列号）
- SensorCount: 2字节（传感器数量，当前为2）
- Sensor 1: 12字节
  - SensorID: 4字节（值为1，对应sensor_1）
  - Value: 8字节（85000，表示85度）
- Sensor 2: 12字节
  - SensorID: 4字节（值为2，对应sensor_2）
  - Value: 8字节（220000，表示220V）

### JSON格式

```json
{
  "device_id": "transformer-001",
  "data": [
    {
      "sensor_id": "temperature",
      "value": 85.0,
      "timestamp": "2024-01-01T00:00:00Z"
    },
    {
      "sensor_id": "voltage",
      "value": 220.0,
      "timestamp": "2024-01-01T00:00:00Z"
    }
  ]
}
```

## 验证结果

### 检查告警

由于当前使用内存存储，告警存储在内存中。可以通过以下方式验证：

1. **查看服务器日志**：检查是否有告警生成
2. **添加调试输出**：在告警生成时打印告警信息
3. **添加查询接口**：后续可以添加REST API查询告警

### 预期告警

根据当前规则配置（`config/rules.yaml`）：

- **rule_001**: 温度 > 85 → warning告警
- **rule_002**: 温度 > 100 → critical告警
- **rule_003**: 电压 > 220 OR 电压 < 200 → warning告警

测试客户端发送的数据：
- 温度：85度 → 应该触发 rule_001
- 电压：220V → 不会触发 rule_003（因为220不在异常范围）

## 故障排查

### 问题1: 连接被拒绝

```
Error: dial tcp [::1]:8080: connect: connection refused
```

**解决方案**：确保服务器已启动

```bash
# 检查服务器是否运行
ps aux | grep scada-server

# 启动服务器
./bin/scada-server -rules=config/rules.yaml
```

### 问题2: 规则未触发

**可能原因**：
1. 传感器ID不匹配（规则中使用sensor_1，但数据中使用其他ID）
2. 数据值不符合规则条件
3. 规则被禁用（enabled: false）

**解决方案**：
1. 检查规则配置中的sensor_id
2. 检查发送的数据值
3. 确保规则enabled为true

### 问题3: 数据解析失败

**可能原因**：
1. 二进制数据格式不正确
2. base64编码/解码问题

**解决方案**：
1. 检查二进制数据格式是否符合BinaryParser的预期
2. 检查HTTP请求中的data字段是否正确编码

## 下一步

1. **添加查询接口**：添加REST API查询告警和事件
2. **添加日志**：在关键位置添加日志输出
3. **性能测试**：测试高并发场景下的性能
4. **集成测试**：编写自动化集成测试

