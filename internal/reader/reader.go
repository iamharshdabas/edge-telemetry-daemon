// Package reader: read packaets via UDP
package reader

import (
	"context"
	"encoding/binary"
	"log"
	"net"
	"sync"
	"sync/atomic"
)

type UDPReader struct {
	conn               *net.UDPConn
	bufferPool         *sync.Pool
	out                chan *[]byte
	packetSize         int
	lastPacketTime     uint64
	PacketsReceived    uint64
	BytesReceived      uint64
	OldPacketsRejected uint64
}

func NewUDPReader(conn *net.UDPConn, bufferPool *sync.Pool, out chan *[]byte, packetSize int) *UDPReader {
	return &UDPReader{
		conn:       conn,
		bufferPool: bufferPool,
		out:        out,
		packetSize: packetSize,
	}
}

func (r *UDPReader) Run(ctx context.Context) {
	defer close(r.out)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		bufPtr := r.bufferPool.Get().(*[]byte)
		buffer := *bufPtr

		// r.conn.ReadFromUDP return ip and port of sender
		// we do not need it, avoiding 2-3 byte per packet
		n, err := r.conn.Read(buffer)
		if err != nil {
			r.bufferPool.Put(bufPtr)
			if ctx.Err() != nil {
				return
			}
			log.Println("Read Error:", err)
			continue
		}

		atomic.AddUint64(&r.PacketsReceived, 1)
		atomic.AddUint64(&r.BytesReceived, uint64(n))

		if n != r.packetSize {
			r.bufferPool.Put(bufPtr)
			log.Printf("warning: received malformed packet of length %d", n)
			continue
		}

		currentPacketTime := binary.LittleEndian.Uint64((*bufPtr)[0:8])
		if currentPacketTime < r.lastPacketTime {
			atomic.AddUint64(&r.OldPacketsRejected, 1)
			r.bufferPool.Put(bufPtr)
			continue
		}
		r.lastPacketTime = currentPacketTime

		select {
		case r.out <- bufPtr:
		case <-ctx.Done():
			r.bufferPool.Put(bufPtr)
			return
		}
	}
}
