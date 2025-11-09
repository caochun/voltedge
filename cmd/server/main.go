package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/reugn/go-streams/flow"
	"github.com/voltedge/scada/internal/adapter"
	"github.com/voltedge/scada/internal/alert"
	"github.com/voltedge/scada/internal/event"
	"github.com/voltedge/scada/internal/parser"
	"github.com/voltedge/scada/internal/rule"
	"github.com/voltedge/scada/internal/storage"
)

func main() {
	// 命令行参数
	httpPort := flag.Int("http-port", 8080, "HTTP server port")
	httpPath := flag.String("http-path", "/api/v1/data", "HTTP data path")
	mqttBroker := flag.String("mqtt-broker", "localhost", "MQTT broker address")
	mqttPort := flag.Int("mqtt-port", 1883, "MQTT broker port")
	mqttTopic := flag.String("mqtt-topic", "scada/data", "MQTT topic")
	mqttClientID := flag.String("mqtt-client-id", "scada-server", "MQTT client ID")
	ruleFile := flag.String("rules", "config/rules.yaml", "Rules configuration file")
	flag.Parse()

	// 创建内存存储
	memStorage := storage.NewMemoryStorage(1000)

	// 加载规则
	ruleLoader := rule.NewLoader()
	rules, err := ruleLoader.LoadFromYAML(*ruleFile)
	if err != nil {
		log.Fatalf("Failed to load rules: %v", err)
	}

	// 创建规则引擎
	ruleEngine := rule.NewEngine()
	if err := ruleEngine.LoadRules(rules); err != nil {
		log.Fatalf("Failed to load rules: %v", err)
	}

	fmt.Printf("Loaded %d rules\n", len(rules))

	// 创建智能解析器（自动识别二进制和JSON格式）
	dataParser := parser.NewSmartParser()
	parserFlow := parser.NewParserFlow(dataParser)

	// 创建规则匹配Flow
	ruleFlow := rule.NewRuleFlow(ruleEngine)

	// 创建事件生成Flow
	eventFlow := event.NewEventFlow()

	// 创建告警生成Flow
	alertFlow := alert.NewAlertFlow()

	// 创建数据存储Sink
	dataSink := storage.NewDataSink(memStorage)
	dataSink.Start()

	// 创建事件存储Sink
	eventSink := storage.NewEventSink(memStorage)
	eventSink.Start()

	// 创建告警Sink（预留通知接口）
	alertSink := alert.NewAlertSink(memStorage, nil) // nil表示暂时不实现通知
	alertSink.Start()

	// 构建处理管道
	// 使用 FanOut 将解析后的数据分流到两个流：
	// 1. 规则处理流：规则匹配 -> 事件生成 -> 告警生成 -> 告警存储
	// 2. 数据存储流：直接存储传感器数据
	
	// 创建HTTP数据源
	httpSource := adapter.NewHTTPSource(*httpPort, *httpPath)
	
	// 参考测试用例：在已构建的流链上使用 FanOut
	// 测试用例：source.Via(filterFlow).Via(toUpperMapFlow) -> FanOut
	// 关键：FanOut 需要在流链的最后一个 Flow 上使用，而不是在 Source 上
	// 这里：先启动 parserFlow，然后在 parserFlow 上使用 FanOut
	parserFlow.Start()
	fanOutFlows := flow.FanOut(parserFlow, 2)

	// 第一个流：规则匹配 -> 事件生成
	ruleMatchedFlow := fanOutFlows[0].Via(ruleFlow).Via(eventFlow)
	
	// 事件流分流：事件生成 -> 告警生成 -> 告警存储 和 事件存储
	eventFanOutFlows := flow.FanOut(ruleMatchedFlow, 2)
	eventFanOutFlows[0].Via(alertFlow).To(alertSink)
	// 使用 DoStream 将事件流连接到事件存储（非阻塞）
	flow.DoStream(eventFanOutFlows[1], eventSink)

	// 第二个流：数据存储（使用 DoStream 非阻塞）
	flow.DoStream(fanOutFlows[1], dataSink)
	
	// 最后连接 HTTP 数据源到解析器
	httpSource.Via(parserFlow)

	// 创建MQTT数据源并连接到解析器（如果需要）
	// 注意：如果MQTT broker不可用，服务器仍会继续运行
	if *mqttBroker != "" {
		mqttSource := adapter.NewMQTTSource(
			*mqttBroker,
			*mqttPort,
			*mqttClientID,
			"", // username
			"", // password
			*mqttTopic,
			0,  // qos
		)
		mqttSource.Via(parserFlow)
		fmt.Println("Note: MQTT connection will be attempted but server will continue if broker is unavailable")
	}

	fmt.Println("SCADA server started")
	fmt.Printf("HTTP server listening on :%d%s\n", *httpPort, *httpPath)
	if *mqttBroker != "" {
		fmt.Printf("MQTT client connected to %s:%d, topic: %s\n", *mqttBroker, *mqttPort, *mqttTopic)
	}

	// 等待中断信号
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	fmt.Println("\nShutting down...")

	// 关闭资源
	if err := httpSource.Close(); err != nil {
		log.Printf("Error closing HTTP source: %v", err)
	}

	fmt.Println("Server stopped")
}

