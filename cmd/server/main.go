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
	"github.com/voltedge/scada/internal/pipeline"
	"github.com/voltedge/scada/internal/rule"
	"github.com/voltedge/scada/internal/storage"
)

func main() {
	// 命令行参数
	tcpHost := flag.String("tcp-host", "0.0.0.0", "TCP server host")
	tcpPort := flag.Int("tcp-port", 4000, "TCP server port for frame ingestion")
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

	// 创建帧组装Flow（将采样帧还原为SensorData）
	frameAssemblerFlow := pipeline.NewFrameAssemblerFlow()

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

	frameAssemblerFlow.Start()
	fanOutFlows := flow.FanOut(frameAssemblerFlow, 2)

	// 第一个流：规则匹配 -> 事件生成
	ruleMatchedFlow := fanOutFlows[0].Via(ruleFlow).Via(eventFlow)

	// 事件流分流：事件生成 -> 告警生成 -> 告警存储 和 事件存储
	eventFanOutFlows := flow.FanOut(ruleMatchedFlow, 2)
	eventFanOutFlows[0].Via(alertFlow).To(alertSink)
	// 使用 DoStream 将事件流连接到事件存储（非阻塞）
	flow.DoStream(eventFanOutFlows[1], eventSink)

	// 第二个流：数据存储（使用 DoStream 非阻塞）
	flow.DoStream(fanOutFlows[1], dataSink)

	// TCP 数据源连接到帧组装Flow
	tcpSource := adapter.NewTCPSource(*tcpHost, *tcpPort)
	tcpSource.Via(frameAssemblerFlow)

	fmt.Println("SCADA server started")
	fmt.Printf("TCP frame server listening on %s:%d\n", *tcpHost, *tcpPort)

	// 等待中断信号
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	fmt.Println("\nShutting down...")

	// 关闭资源
	if err := tcpSource.Close(); err != nil {
		log.Printf("Error closing TCP source: %v", err)
	}

	fmt.Println("Server stopped")
}
