package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/iamharshdabas/edge-telemetry-daemon/internal/reader"
	"github.com/iamharshdabas/edge-telemetry-daemon/internal/writer"
)

type cfg struct {
	BatchSize  int
	SampleSize int
	PacketSize int
}

func newConfig() cfg {
	return cfg{
		BatchSize:  5,   // number of packets in udp batch
		SampleSize: 20,  // size of one packet in udp batch
		PacketSize: 100, // BatchSize * SampleSize
	}
}

func main() {
	startTime := time.Now()

	go func() {
		log.Println("Pprof diagnostic server listening on :6060")
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()

	cfg := newConfig()
	conn := newConn()
	defer conn.Close()

	bufferPool := newBufferPool(cfg.PacketSize)
	packetBuffer := make(chan *[]byte, 10000) // large buffer to survive bursts

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	w := writer.NewDiskWriter(packetBuffer, bufferPool)
	r := reader.NewUDPReader(conn, bufferPool, packetBuffer, cfg.PacketSize)

	log.Println("Server started. Send UDP traffic on :8080. Press Ctrl+C to stop and view stats...")

	// when we do not have udp data at kernel space conn.Read will block the loop
	// so we have to manually close the connection if we want to safely exit
	go func() {
		<-ctx.Done()
		func() {
			if err := conn.Close(); err != nil {
				log.Fatal(err) // just exit now...
			}
		}()
	}()

	go r.Run(ctx)

	// block the main thread until the channel is closed and data is flushed
	if err := w.Run(); err != nil {
		log.Printf("Writer shutdown error: %v", err)
	}

	printStats(r, w, startTime, cfg)
}

func newConn() *net.UDPConn {
	addr, err := net.ResolveUDPAddr("udp", "127.0.0.1:8080")
	if err != nil {
		log.Fatal(fmt.Errorf("failed to resolve addr: %w", err))
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		log.Fatal(fmt.Errorf("failed to listen udp: %w", err))
	}

	// Optimize OS buffer for high throughput
	if err := conn.SetReadBuffer(10 * 1024 * 1024); err != nil {
		log.Printf("Warning: Failed to set OS read buffer: %v", err)
	}

	return conn
}

func newBufferPool(size int) *sync.Pool {
	return &sync.Pool{
		New: func() any {
			b := make([]byte, size)
			return &b
		},
	}
}

func printStats(r *reader.UDPReader, w *writer.DiskWriter, start time.Time, cfg cfg) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	runDuration := time.Since(start)

	recvPackets := atomic.LoadUint64(&r.PacketsReceived)
	recvBytes := atomic.LoadUint64(&r.BytesReceived)
	oldPacketsRejected := atomic.LoadUint64(&r.OldPacketsRejected)
	storedPackets := atomic.LoadUint64(&w.PacketsWritten)
	storedBytes := atomic.LoadUint64(&w.BytesWritten)

	totalRows := storedPackets * uint64(cfg.BatchSize)

	fmt.Println("\n=======================================")
	fmt.Println("       PERFORMANCE AUTOPSY REPORT       ")
	fmt.Println("=======================================")

	fmt.Println("[EXECUTION METRICS]")
	fmt.Printf("Total Run Time       : %v\n", runDuration)
	fmt.Printf("Total Rows Saved     : %d\n", totalRows)

	recvMB := float64(recvBytes) / 1024.0 / 1024.0
	storedMB := float64(storedBytes) / 1024.0 / 1024.0

	fmt.Println("\n[DATA INGESTION]")
	fmt.Printf("Packets Received     : %d\n", recvPackets)
	fmt.Printf("Bytes Received       : %d (%.2f MB)\n", recvBytes, recvMB)
	fmt.Printf("Old Packets Rejected : %d\n", oldPacketsRejected)

	fmt.Println("\n[DISK STORAGE]")
	fmt.Printf("Packets Written      : %d\n", storedPackets)
	fmt.Printf("Bytes Written        : %d (%.2f MB)\n", storedBytes, storedMB)

	fmt.Println("\n[PIPELINE INTEGRITY]")
	dropped := recvPackets - oldPacketsRejected - storedPackets
	if dropped > 0 {
		fmt.Printf("Internal Drops       : %d packets lost in memory queue\n", dropped)
	} else {
		fmt.Printf("Internal Drops       : 0 (Perfect Transfer)\n")
	}

	fmt.Printf("\nHeap Objects (Total) : %d (Expect < 500 from startup)\n", m.Mallocs)
	fmt.Printf("Live Heap RAM        : %.2f KB\n", float64(m.Alloc)/1024.0)

	fmt.Println("\n[GARBAGE COLLECTION & MEMORY]")
	fmt.Printf("Total GC Cycles Run  : %d\n", m.NumGC)

	if m.NumGC == 0 {
		fmt.Println(">> RESULT: ZERO-ALLOCATION ACHIEVED <<")
	}

	fmt.Println("=======================================")
}
