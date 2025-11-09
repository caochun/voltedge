package adapter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/reugn/go-streams"
	"github.com/voltedge/scada/pkg/models"
)

// HTTPSource HTTP数据源
type HTTPSource struct {
	port       int
	path       string
	out        chan interface{}
	httpServer *http.Server
}

// NewHTTPSource 创建HTTP数据源
func NewHTTPSource(port int, path string) *HTTPSource {
	return &HTTPSource{
		port: port,
		path: path,
		out:  make(chan interface{}),
	}
}

// Via 实现Source接口
func (s *HTTPSource) Via(flow streams.Flow) streams.Flow {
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

// start 启动HTTP服务器并开始发送数据
func (s *HTTPSource) start() {
	go s.startHTTPServer()
}

// Out 实现Source接口
func (s *HTTPSource) Out() <-chan interface{} {
	return s.out
}

// startHTTPServer 启动HTTP服务器
func (s *HTTPSource) startHTTPServer() {
	mux := http.NewServeMux()
	mux.HandleFunc(s.path, s.handleData)
	
	s.httpServer = &http.Server{
		Addr:    fmt.Sprintf(":%d", s.port),
		Handler: mux,
	}
	
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		panic(fmt.Sprintf("HTTP server error: %v", err))
	}
}

// handleData 处理数据请求
func (s *HTTPSource) handleData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()
	
	// 解析请求体
	var request struct {
		DeviceID string          `json:"device_id"`
		Data     json.RawMessage `json:"data"` // 可以是单个数据包或数组
		Packets  []json.RawMessage `json:"packets,omitempty"` // 批量数据包
	}
	
	if err := json.Unmarshal(body, &request); err != nil {
		// 如果不是JSON格式，尝试作为二进制数据处理
		s.handleBinaryData(request.DeviceID, body)
		w.WriteHeader(http.StatusOK)
		return
	}
	
	// 处理批量数据包
	if len(request.Packets) > 0 {
		for _, packetData := range request.Packets {
			s.handlePacket(request.DeviceID, packetData)
		}
	} else if len(request.Data) > 0 {
		// 单个数据包
		s.handlePacket(request.DeviceID, request.Data)
	} else {
		// 尝试直接解析为二进制数据
		s.handleBinaryData(request.DeviceID, body)
	}
	
	w.WriteHeader(http.StatusOK)
}

// handlePacket 处理单个数据包
func (s *HTTPSource) handlePacket(deviceID string, data json.RawMessage) {
	// 尝试解析为JSON字符串（可能是base64编码的二进制数据）
	var dataStr string
	if err := json.Unmarshal(data, &dataStr); err == nil {
		// 尝试base64解码
		if binaryData, err := base64.StdEncoding.DecodeString(dataStr); err == nil {
			// base64编码的二进制数据
			fmt.Printf("[HTTP] [%s] Received base64-encoded binary data: device=%s, decoded_size=%d bytes\n", 
				time.Now().Format("2006-01-02 15:04:05"), deviceID, len(binaryData))
			s.handleBinaryData(deviceID, binaryData)
			return
		}
		// 如果不是base64，作为普通字符串处理
		s.handleBinaryData(deviceID, []byte(dataStr))
		return
	}
	
	// 尝试解析为JSON对象
	var jsonData map[string]interface{}
	if err := json.Unmarshal(data, &jsonData); err == nil {
		// JSON格式数据
		packet := &models.RawDataPacket{
			DeviceID:  deviceID,
			Protocol:  "http",
			Data:      data,
			Timestamp: time.Now(),
			Metadata:  make(map[string]string),
		}
		fmt.Printf("[HTTP] [%s] Received JSON data packet: device=%s, size=%d bytes\n", 
			time.Now().Format("2006-01-02 15:04:05"), deviceID, len(data))
		s.out <- packet
		return
	}
	
	// 二进制数据
	s.handleBinaryData(deviceID, data)
}

// handleBinaryData 处理二进制数据
func (s *HTTPSource) handleBinaryData(deviceID string, data []byte) {
	packet := &models.RawDataPacket{
		DeviceID:  deviceID,
		Protocol:  "http",
		Data:      data,
		Timestamp: time.Now(),
		Metadata:  make(map[string]string),
	}
	fmt.Printf("[HTTP] [%s] Received binary data packet: device=%s, size=%d bytes\n", 
		time.Now().Format("2006-01-02 15:04:05"), deviceID, len(data))
	s.out <- packet
}

// Close 关闭HTTP服务器
func (s *HTTPSource) Close() error {
	if s.httpServer != nil {
		return s.httpServer.Close()
	}
	close(s.out)
	return nil
}

