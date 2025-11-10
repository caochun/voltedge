package adapter

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/reugn/go-streams"
	"github.com/voltedge/scada/internal/protocol"
)

// TCPSource 负责接收采样数据帧并向下游传递。
type TCPSource struct {
	addr        string
	out         chan interface{}
	listener    net.Listener
	sectorState *sectorState
}

// NewTCPSource 创建TCP数据源。
func NewTCPSource(host string, port int) *TCPSource {
	addr := fmt.Sprintf("%s:%d", host, port)
	return &TCPSource{
		addr:        addr,
		out:         make(chan interface{}),
		sectorState: newSectorState(),
	}
}

// Out 实现 Source 接口。
func (s *TCPSource) Out() <-chan interface{} {
	return s.out
}

// Via 实现 Source 接口。
func (s *TCPSource) Via(flow streams.Flow) streams.Flow {
	s.start()

	go func() {
		for elem := range s.out {
			flow.In() <- elem
		}
		close(flow.In())
	}()

	return flow
}

// Close 关闭监听。
func (s *TCPSource) Close() error {
	if s.listener != nil {
		return s.listener.Close()
	}
	close(s.out)
	return nil
}

func (s *TCPSource) start() {
	go func() {
		ln, err := net.Listen("tcp", s.addr)
		if err != nil {
			panic(fmt.Sprintf("failed to listen on %s: %v", s.addr, err))
		}

		s.listener = ln
		fmt.Printf("[TCP] Listening on %s\n", s.addr)

		for {
			conn, err := ln.Accept()
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Temporary() {
					time.Sleep(100 * time.Millisecond)
					continue
				}
				fmt.Printf("[TCP] accept error: %v\n", err)
				return
			}

			go s.handleConnection(conn)
		}
	}()
}

func (s *TCPSource) handleConnection(conn net.Conn) {
	defer conn.Close()

	reader := bufio.NewReader(conn)

	for {
		buf := make([]byte, protocol.SamplingFrameSize)
		if _, err := io.ReadFull(reader, buf); err != nil {
			if err != io.EOF {
				fmt.Printf("[TCP] read error: %v\n", err)
			}
			return
		}

		frame, err := protocol.ParseSamplingFrame(buf)
		if err != nil {
			fmt.Printf("[TCP] frame parse error: %v\n", err)
			continue
		}

		nextSector := s.sectorState.Update(frame.DeviceCode, frame.SectorID)

		var ack [4]byte
		binary.BigEndian.PutUint32(ack[:], nextSector)
		if _, err := conn.Write(ack[:]); err != nil {
			fmt.Printf("[TCP] ack write error: %v\n", err)
			return
		}

		s.out <- frame
	}
}

type sectorState struct {
	mu    sync.Mutex
	store map[uint16]uint32
}

func newSectorState() *sectorState {
	return &sectorState{
		store: make(map[uint16]uint32),
	}
}

func (s *sectorState) Update(deviceCode uint16, sector uint32) uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.store[deviceCode] = sector
	return sector + 1
}
