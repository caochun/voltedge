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

	readTimeout time.Duration
}

// NewTCPSource 创建TCP数据源。
func NewTCPSource(host string, port int) *TCPSource {
	addr := fmt.Sprintf("%s:%d", host, port)
	return &TCPSource{
		addr:        addr,
		out:         make(chan interface{}),
		sectorState: newSectorState(),
		readTimeout: 5 * time.Second,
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
	fmt.Printf("[TCP] connection established: %s\n", conn.RemoteAddr())

	for {
		if err := conn.SetReadDeadline(time.Now().Add(s.readTimeout)); err != nil {
			fmt.Printf("[TCP] set deadline error: %v\n", err)
			return
		}

		buf := make([]byte, protocol.SamplingFrameSize)
		if _, err := io.ReadFull(reader, buf); err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				fmt.Printf("[TCP] read timeout: %s\n", conn.RemoteAddr())
			} else if err != io.EOF {
				fmt.Printf("[TCP] read error: %v\n", err)
			}
			return
		}

		frame, crcOK, err := protocol.DecodeSamplingFrame(buf)
		if err != nil {
			fmt.Printf("[TCP] frame decode error: %v\n", err)
			s.writeAck(conn, 0)
			continue
		}

		if !crcOK {
			expected := s.sectorState.Expected(frame.DeviceCode)
			fmt.Printf("[TCP] crc mismatch detected: device=%04X sector=%d expected=%d\n",
				frame.DeviceCode, frame.SectorID, expected)
			s.writeAck(conn, expected)
			continue
		}

		action, ack := s.sectorState.Register(frame.DeviceCode, frame.SectorID)
		switch action {
		case decisionAccept:
			if err := s.writeAck(conn, ack); err != nil {
				fmt.Printf("[TCP] ack write error: %v\n", err)
				return
			}
			s.out <- frame
		case decisionDuplicate:
			fmt.Printf("[TCP] duplicate frame ignored: device=%04X sector=%d expected=%d\n",
				frame.DeviceCode, frame.SectorID, ack)
			if err := s.writeAck(conn, ack); err != nil {
				fmt.Printf("[TCP] ack write error: %v\n", err)
				return
			}
		case decisionGap:
			fmt.Printf("[TCP] missing frame detected: device=%04X received=%d expected=%d\n",
				frame.DeviceCode, frame.SectorID, ack)
			if err := s.writeAck(conn, ack); err != nil {
				fmt.Printf("[TCP] ack write error: %v\n", err)
				return
			}
		}
	}
}

func (s *TCPSource) writeAck(conn net.Conn, nextSector uint32) error {
	var ack [4]byte
	binary.BigEndian.PutUint32(ack[:], nextSector)
	_, err := conn.Write(ack[:])
	return err
}

type sectorState struct {
	mu    sync.Mutex
	store map[uint16]*deviceState
}

type deviceState struct {
	expected    uint32
	initialized bool
	lastActive  time.Time
}

func newSectorState() *sectorState {
	return &sectorState{
		store: make(map[uint16]*deviceState),
	}
}

func (s *sectorState) Expected(deviceCode uint16) uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.get(deviceCode)
	if !state.initialized {
		return 0
	}
	return state.expected
}

func (s *sectorState) Register(deviceCode uint16, sector uint32) (decisionType, uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.get(deviceCode)

	if !state.initialized {
		state.initialized = true
		state.expected = sector
	}

	if state.initialized && sector == 0 && state.expected != 0 {
		// 设备重启，从0重新开始
		state.expected = 0
	}

	expected := state.expected
	state.lastActive = time.Now()

	switch {
	case sector < expected:
		return decisionDuplicate, expected
	case sector > expected:
		return decisionGap, expected
	default:
		state.expected = sector + 1
		return decisionAccept, state.expected
	}
}

func (s *sectorState) get(deviceCode uint16) *deviceState {
	if state, ok := s.store[deviceCode]; ok {
		return state
	}
	state := &deviceState{}
	s.store[deviceCode] = state
	return state
}

type decisionType int

const (
	decisionAccept decisionType = iota
	decisionDuplicate
	decisionGap
)
