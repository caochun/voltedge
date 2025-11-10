package crc16

import "encoding/binary"

const (
	poly    = 0xA001
	initCRC = 0xFFFF
)

// Sum 计算CRC16(Modbus)校验码，计算顺序为：1024字节载荷 + 扇区号(4B) + 装置地址码(2B)。
func Sum(payload []byte, sectorID uint32, deviceCode uint16) uint16 {
	crc := update(initCRC, payload)

	var tail [6]byte
	binary.BigEndian.PutUint32(tail[:4], sectorID)
	binary.BigEndian.PutUint16(tail[4:], deviceCode)

	crc = update(crc, tail[:])
	return crc
}

func update(crc uint16, data []byte) uint16 {
	for _, b := range data {
		crc ^= uint16(b)
		for i := 0; i < 8; i++ {
			if crc&0x0001 != 0 {
				crc = (crc >> 1) ^ poly
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}
