package adapter

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/eclipse/paho.mqtt.golang"
	"github.com/reugn/go-streams"
	"github.com/voltedge/scada/pkg/models"
)

// MQTTSource MQTT数据源
type MQTTSource struct {
	broker     string
	port       int
	clientID   string
	username   string
	password   string
	topic      string
	qos        byte
	client     mqtt.Client
	out        chan interface{}
}

// NewMQTTSource 创建MQTT数据源
func NewMQTTSource(broker string, port int, clientID, username, password, topic string, qos byte) *MQTTSource {
	return &MQTTSource{
		broker:   broker,
		port:     port,
		clientID: clientID,
		username: username,
		password: password,
		topic:    topic,
		qos:      qos,
		out:      make(chan interface{}),
	}
}

// Via 实现Source接口
func (s *MQTTSource) Via(flow streams.Flow) streams.Flow {
	s.start()
	
	// 启动goroutine将数据从Source发送到Flow
	go func() {
		for elem := range s.out {
			flow.In() <- elem
		}
		close(flow.In())
	}()
	
	return flow
}

// start 启动MQTT连接并开始发送数据
func (s *MQTTSource) start() {
	go s.connect()
}

// Out 实现Source接口
func (s *MQTTSource) Out() <-chan interface{} {
	return s.out
}

// connect 连接MQTT broker
func (s *MQTTSource) connect() {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(fmt.Sprintf("tcp://%s:%d", s.broker, s.port))
	opts.SetClientID(s.clientID)
	
	if s.username != "" {
		opts.SetUsername(s.username)
	}
	if s.password != "" {
		opts.SetPassword(s.password)
	}
	
	opts.SetDefaultPublishHandler(s.messageHandler)
	opts.OnConnect = s.onConnect
	opts.OnConnectionLost = s.onConnectionLost
	
	// 设置自动重连
	opts.SetAutoReconnect(true)
	opts.SetConnectRetry(true)
	opts.SetConnectRetryInterval(5 * time.Second)
	
	s.client = mqtt.NewClient(opts)
	
	// 尝试连接，但不panic
	if token := s.client.Connect(); token.Wait() && token.Error() != nil {
		fmt.Printf("MQTT connection error (will retry): %v\n", token.Error())
		// 不panic，允许服务器继续运行
		return
	}
}

// onConnect 连接成功回调
func (s *MQTTSource) onConnect(client mqtt.Client) {
	if token := client.Subscribe(s.topic, s.qos, nil); token.Wait() && token.Error() != nil {
		panic(fmt.Sprintf("MQTT subscribe error: %v", token.Error()))
	}
}

// onConnectionLost 连接丢失回调
func (s *MQTTSource) onConnectionLost(client mqtt.Client, err error) {
	// 可以在这里实现重连逻辑
	fmt.Printf("MQTT connection lost: %v\n", err)
}

// messageHandler 消息处理
func (s *MQTTSource) messageHandler(client mqtt.Client, msg mqtt.Message) {
	// 解析消息
	var request struct {
		DeviceID string          `json:"device_id"`
		Data     json.RawMessage `json:"data"`
		Packets  []json.RawMessage `json:"packets,omitempty"`
	}
	
	// 尝试解析为JSON
	if err := json.Unmarshal(msg.Payload(), &request); err == nil {
		// JSON格式
		if len(request.Packets) > 0 {
			// 批量数据包
			for _, packetData := range request.Packets {
				s.handlePacket(request.DeviceID, packetData)
			}
		} else if len(request.Data) > 0 {
			// 单个数据包
			s.handlePacket(request.DeviceID, request.Data)
		}
	} else {
		// 二进制数据
		s.handleBinaryData(string(msg.Topic()), msg.Payload())
	}
}

// handlePacket 处理单个数据包
func (s *MQTTSource) handlePacket(deviceID string, data json.RawMessage) {
	packet := &models.RawDataPacket{
		DeviceID:  deviceID,
		Protocol:  "mqtt",
		Data:      data,
		Timestamp: time.Now(),
		Metadata:  make(map[string]string),
	}
	s.out <- packet
}

// handleBinaryData 处理二进制数据
func (s *MQTTSource) handleBinaryData(deviceID string, data []byte) {
	packet := &models.RawDataPacket{
		DeviceID:  deviceID,
		Protocol:  "mqtt",
		Data:      data,
		Timestamp: time.Now(),
		Metadata:  make(map[string]string),
	}
	s.out <- packet
}

// Close 关闭MQTT连接
func (s *MQTTSource) Close() error {
	if s.client != nil && s.client.IsConnected() {
		s.client.Disconnect(250)
	}
	close(s.out)
	return nil
}

