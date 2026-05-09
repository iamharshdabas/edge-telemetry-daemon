package main

import (
	"context"
	"encoding/binary"
	"log"
	"math"
	"net"
	"time"
)

const (
	BatchSize  = 5  // size of udp batch packets
	SampleSize = 20 // 8 (time) + 6*2 (sensors) = 20 bytes
	PacketSize = BatchSize * SampleSize
)

type SensorData struct {
	Timestamp int64
	Thumb     uint16
	Index     uint16
	Middle    uint16
	Ring      uint16
	Pinky     uint16
	Palm      uint16
}

func (s SensorData) Pack(buf []byte) {
	binary.LittleEndian.PutUint64(buf[0:8], uint64(s.Timestamp))
	binary.LittleEndian.PutUint16(buf[8:10], s.Thumb)
	binary.LittleEndian.PutUint16(buf[10:12], s.Index)
	binary.LittleEndian.PutUint16(buf[12:14], s.Middle)
	binary.LittleEndian.PutUint16(buf[14:16], s.Ring)
	binary.LittleEndian.PutUint16(buf[16:18], s.Pinky)
	binary.LittleEndian.PutUint16(buf[18:20], s.Palm)
}

var sineSteps float64

func readHardware() SensorData {
	sineSteps += 0.05

	basePressure := (math.Sin(sineSteps) + 1) / 2

	scale := func(i float64, m float64) uint16 {
		// a 12-bit ADC range is 0-4095
		max := 4095.0
		v := i * m * max
		if v > max {
			v = max
		}
		return uint16(v)
	}

	return SensorData{
		Timestamp: time.Now().UnixMilli(),
		Thumb:     scale(basePressure, 0.8),
		Index:     scale(basePressure, 1.0),
		Middle:    scale(basePressure, 0.95),
		Ring:      scale(basePressure, 0.7),
		Pinky:     scale(basePressure, 0.5),
		Palm:      scale(basePressure, 1.2),
	}
}

func main() {
	addr, err := net.ResolveUDPAddr("udp", "127.0.0.1:8080")
	if err != nil {
		log.Fatal("failed to resolve addr", err)
	}

	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		log.Fatal("failed to dial", err)
	}
	defer conn.Close()

	// Keep the UDP payload well below the standard Ethernet MTU.
	var batchBuffer [PacketSize]byte
	count := 0
	pendingBatches := make([][PacketSize]byte, 0, 1000)

	ctxTimeout, cancel := context.WithTimeout(context.Background(), 24*time.Hour)
	defer cancel()

	sampleTicker := time.NewTicker(time.Microsecond)
	defer sampleTicker.Stop()

	burstTicker := time.NewTicker(time.Second)
	defer burstTicker.Stop()

	for {
		select {
		case <-sampleTicker.C:
			s := readHardware()
			offset := count * SampleSize
			s.Pack(batchBuffer[offset : offset+SampleSize])
			count++

			if count >= BatchSize {
				pendingBatches = append(pendingBatches, batchBuffer)
				count = 0
			}
		case <-burstTicker.C:
			for i := range pendingBatches {
				if _, err := conn.Write(pendingBatches[i][:]); err != nil {
					log.Printf("Network write failed: %v", err)
				}
			}
			pendingBatches = pendingBatches[:0]
		case <-ctxTimeout.Done():
			return
		}
	}
}
