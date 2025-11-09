#!/bin/bash

# 测试脚本：启动服务器并发送测试数据

echo "=========================================="
echo "SCADA System Test Script"
echo "=========================================="

# 检查服务器是否已运行
if pgrep -f "scada-server" > /dev/null; then
    echo "Server is already running"
    SERVER_PID=$(pgrep -f "scada-server")
    echo "Server PID: $SERVER_PID"
else
    echo "Starting SCADA server..."
    ./bin/scada-server -rules=config/rules.yaml > /tmp/scada-server.log 2>&1 &
    SERVER_PID=$!
    echo "Server started with PID: $SERVER_PID"
    
    # 等待服务器启动
    echo "Waiting for server to start..."
    sleep 3
    
    # 检查服务器是否成功启动
    if ! ps -p $SERVER_PID > /dev/null; then
        echo "ERROR: Server failed to start!"
        echo "Log output:"
        cat /tmp/scada-server.log
        exit 1
    fi
fi

echo ""
echo "=========================================="
echo "Sending test data..."
echo "=========================================="

# 测试1: 发送二进制数据包（温度85度，应该触发warning告警）
echo ""
echo "Test 1: Sending binary packet (temperature: 85°C, should trigger warning)"
./bin/test-client -count=1 -type=binary

sleep 2

# 测试2: 发送JSON数据包
echo ""
echo "Test 2: Sending JSON packet"
./bin/test-client -count=1 -type=json

sleep 2

# 测试3: 发送多个数据包
echo ""
echo "Test 3: Sending multiple packets"
./bin/test-client -count=3 -interval=1s -type=binary

echo ""
echo "=========================================="
echo "Tests completed!"
echo "=========================================="
echo ""
echo "Server is still running (PID: $SERVER_PID)"
echo "To stop the server, run: kill $SERVER_PID"
echo "Or press Ctrl+C to stop this script and the server"

# 等待用户中断
trap "echo ''; echo 'Stopping server...'; kill $SERVER_PID 2>/dev/null; exit" INT TERM
wait $SERVER_PID

