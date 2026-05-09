package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"sync"

	"github.com/iamharshdabas/edge-telemetry-daemon/internal/sensor"
)

const (
	BatchSize  = 5  // size of udp batch packets
	SampleSize = 20 // 8 (time) + 6*2 (sensors) = 20 bytes
	PacketSize = BatchSize * SampleSize
)

func main() {
	file, err := os.OpenFile("data.bin", os.O_RDONLY, 0o666)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()

	readBufferPool := sync.Pool{
		New: func() any {
			b := make([]byte, SampleSize)
			return &b
		},
	}

	stat, err := file.Stat()
	if err != nil {
		log.Fatal(err)
	}

	var (
		totalRows     = uint64(stat.Size() / SampleSize)
		corruptedRows uint64
		validRows     uint64
	)

	for row := uint64(0); row < totalRows; row++ {
		b := readBufferPool.Get().(*[]byte)
		n, err := io.ReadFull(file, *b)
		if err != nil {
			readBufferPool.Put(b)
			log.Fatal(err)
		}

		if n != SampleSize || !sensor.VerifySensorData(*b) {
			corruptedRows++
		} else {
			validRows++
		}

		readBufferPool.Put(b)
	}

	if stat.Size()%SampleSize != 0 {
		corruptedRows++
	}

	fmt.Printf("Total Rows     : %d\n", totalRows)
	fmt.Printf("Valid Rows     : %d\n", validRows)
	fmt.Printf("Corrupted Rows : %d\n", corruptedRows)
}
