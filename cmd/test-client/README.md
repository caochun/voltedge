# 测试客户端

用于测试SCADA系统的HTTP客户端工具。

## 使用方法

### 基本用法

```bash
# 发送单个二进制数据包
go run cmd/test-client/main.go

# 发送JSON格式数据包
go run cmd/test-client/main.go -type=json

# 发送多个数据包
go run cmd/test-client/main.go -count=10 -interval=2s

# 指定服务器地址和设备ID
go run cmd/test-client/main.go -url=http://localhost:8080/api/v1/data -device=transformer-001
```

### 命令行参数

- `-url`: SCADA服务器URL（默认：http://localhost:8080/api/v1/data）
- `-device`: 设备ID（默认：transformer-001）
- `-type`: 数据类型，binary或json（默认：binary）
- `-count`: 发送的数据包数量（默认：1）
- `-interval`: 数据包之间的间隔时间（默认：1s）

### 测试场景

#### 1. 测试温度告警规则

```bash
# 发送温度85度的数据（应该触发warning告警）
go run cmd/test-client/main.go -type=binary

# 发送温度100度的数据（应该触发critical告警）
# 需要修改代码中的温度值
```

#### 2. 测试批量数据

```bash
# 发送10个数据包，间隔2秒
go run cmd/test-client/main.go -count=10 -interval=2s
```

#### 3. 测试不同设备

```bash
# 发送到不同设备
go run cmd/test-client/main.go -device=transformer-002
```

## 数据格式

### 二进制格式

- Header: 4字节（序列号）
- SensorCount: 2字节（传感器数量）
- Sensor数据：每个传感器12字节
  - SensorID: 4字节
  - Value: 8字节（放大1000倍的整数值）

### JSON格式

```json
{
  "device_id": "transformer-001",
  "data": [
    {
      "sensor_id": "temperature",
      "value": 85.0,
      "timestamp": "2024-01-01T00:00:00Z"
    }
  ]
}
```

