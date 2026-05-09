package writer

import (
	"sync"
	"testing"
	"time"
)

func BenchmarkDiskWriter(b *testing.B) {
	const packetSize = 100

	bufferPool := &sync.Pool{
		New: func() any {
			buf := make([]byte, packetSize)
			return &buf
		},
	}

	packetBuffer := make(chan *[]byte, 10000)
	writer := &DiskWriter{
		bufferPool: bufferPool,
		buffer:     packetBuffer,
		filePath:   b.TempDir() + "/data.bin",
		flushEvery: time.Hour,
	}

	done := make(chan error, 1)
	go func() {
		done <- writer.Run()
	}()

	b.SetBytes(packetSize)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		packetBuffer <- bufferPool.Get().(*[]byte)
	}

	b.StopTimer()
	close(packetBuffer)

	if err := <-done; err != nil {
		b.Fatal(err)
	}

}
