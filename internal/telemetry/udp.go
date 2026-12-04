package telemetry

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"
)

// One JSON object per datagram, including unsupported packets. []byte is
// base64 encoded by encoding/json. The timestamp is the receiver's UTC clock.
type record struct {
	Received time.Time `json:"received"`
	Packet   []byte    `json:"packet"`
}

func RunUDP(ctx context.Context, addr string, capture io.Writer, emit func(Sample)) error {
	local, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return err
	}
	if !local.IP.IsLoopback() {
		return fmt.Errorf("приём UDP доступен только на локальном адресе 127.0.0.1 или ::1")
	}
	conn, err := net.ListenUDP("udp", local)
	if err != nil {
		return err
	}
	defer conn.Close()
	return receive(ctx, conn, capture, emit)
}
func receive(ctx context.Context, conn *net.UDPConn, capture io.Writer, emit func(Sample)) error {
	stop := context.AfterFunc(ctx, func() { conn.SetReadDeadline(time.Now()) })
	defer stop()
	buf := make([]byte, 65535)
	enc := json.NewEncoder(capture)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if capture != nil {
			if err := enc.Encode(record{now, buf[:n]}); err != nil {
				return fmt.Errorf("запись UDP: %w", err)
			}
		}
		if s, err := Decode(buf[:n], now); err == nil {
			emit(s)
		}
	}
}

// Replay reproduces arrival gaps, including the time taken by invalid packets.
// Received is a fresh local clock, so replay can use normal link timeouts.
func Replay(ctx context.Context, capture io.Reader, emit func(Sample)) error {
	sc := bufio.NewScanner(capture)
	sc.Buffer(make([]byte, 4096), 128*1024)
	var first, prev, start time.Time
	for line := 1; sc.Scan(); line++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		var r record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return fmt.Errorf("строка %d: %w", line, err)
		}
		if r.Received.IsZero() || r.Received.Before(prev) || r.Packet == nil || len(r.Packet) > 65535 {
			return fmt.Errorf("строка %d: повреждённая запись UDP", line)
		}
		if first.IsZero() {
			first = r.Received
			start = time.Now()
		}
		prev = r.Received
		if wait := time.Until(start.Add(r.Received.Sub(first))); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		if s, err := Decode(r.Packet, time.Now()); err == nil {
			emit(s)
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if first.IsZero() {
		return fmt.Errorf("запись UDP пуста")
	}
	return nil
}
