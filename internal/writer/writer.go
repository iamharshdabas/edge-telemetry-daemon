// Package writer: write packets to file
package writer

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

type DiskWriter struct {
	bufferPool *sync.Pool
	buffer     <-chan *[]byte
	filePath   string
	flushEvery time.Duration

	PacketsWritten uint64
	BytesWritten   uint64
}

func NewDiskWriter(buffer <-chan *[]byte, bufferPool *sync.Pool) *DiskWriter {
	return &DiskWriter{
		bufferPool: bufferPool,
		buffer:     buffer,
		filePath:   "data.bin",
		flushEvery: 2 * time.Second,
	}
}

func (d *DiskWriter) Run() error {
	file, err := os.OpenFile(d.filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o666)
	if err != nil {
		return fmt.Errorf("open output file: %w", err)
	}
	defer file.Close()

	writer := bufio.NewWriterSize(file, 32*1024)
	defer func() {
		if err := writer.Flush(); err != nil {
			log.Println("final flush error:", err)
		}
	}()

	t := time.NewTicker(d.flushEvery)
	defer t.Stop()

loop:
	for {
		select {
		case bufPtr, ok := <-d.buffer:
			if !ok {
				break loop
			}
			n, err := writer.Write(*bufPtr)
			if err != nil {
				log.Println(err)
			} else {
				atomic.AddUint64(&d.PacketsWritten, 1)
				atomic.AddUint64(&d.BytesWritten, uint64(n))
			}
			d.bufferPool.Put(bufPtr)
		case <-t.C:
			if err := writer.Flush(); err != nil {
				log.Println(err)
			}
		}
	}

	return nil
}
