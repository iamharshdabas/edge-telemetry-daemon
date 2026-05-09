package sensor

import (
	"encoding/binary"
	"math"
	"time"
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

type Sensor struct {
	sineSteps float64
}

func (s *Sensor) scale(i float64, m float64) uint16 {
	// a 12-bit ADC range is 0-4095
	max := 4095.0
	v := i * m * max
	if v > max {
		v = max
	}
	return uint16(v)
}

func (s *Sensor) CreateSensorData(buf []byte) {
	s.sineSteps += 0.05

	basePressure := (math.Sin(s.sineSteps) + 1) / 2

	data := SensorData{
		Timestamp: time.Now().UnixMilli(),
		Thumb:     s.scale(basePressure, 0.8),
		Index:     s.scale(basePressure, 1.0),
		Middle:    s.scale(basePressure, 0.95),
		Ring:      s.scale(basePressure, 0.7),
		Pinky:     s.scale(basePressure, 0.5),
		Palm:      s.scale(basePressure, 1.2),
	}

	binary.LittleEndian.PutUint64(buf[0:8], uint64(data.Timestamp))
	binary.LittleEndian.PutUint16(buf[8:10], data.Thumb)
	binary.LittleEndian.PutUint16(buf[10:12], data.Index)
	binary.LittleEndian.PutUint16(buf[12:14], data.Middle)
	binary.LittleEndian.PutUint16(buf[14:16], data.Ring)
	binary.LittleEndian.PutUint16(buf[16:18], data.Pinky)
	binary.LittleEndian.PutUint16(buf[18:20], data.Palm)
}

func VerifySensorData(buf []byte) bool {
	if len(buf) != 20 {
		return false
	}

	timestamp := binary.LittleEndian.Uint64(buf[0:8])
	thumb := binary.LittleEndian.Uint16(buf[8:10])
	index := binary.LittleEndian.Uint16(buf[10:12])
	middle := binary.LittleEndian.Uint16(buf[12:14])
	ring := binary.LittleEndian.Uint16(buf[14:16])
	pinky := binary.LittleEndian.Uint16(buf[16:18])
	palm := binary.LittleEndian.Uint16(buf[18:20])

	if timestamp == 0 {
		return false
	}

	values := [...]uint16{thumb, index, middle, ring, pinky, palm}
	for _, value := range values {
		if value > 4095 {
			return false
		}
	}

	return thumb <= index &&
		middle <= index &&
		ring <= thumb &&
		pinky <= ring &&
		index <= palm
}
