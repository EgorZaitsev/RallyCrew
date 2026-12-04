package telemetry

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"net"
	"reflect"
	"testing"
	"time"
)

func packet(sec, m, ms float32) []byte {
	b := make([]byte, 264)
	for i, v := range map[int]float32{0: 111, 4: sec, 8: m, 28: ms} {
		binary.LittleEndian.PutUint32(b[i:], math.Float32bits(v))
	}
	return b
}
func TestDecode(t *testing.T) {
	now := time.Now()
	s, err := Decode(packet(1.25, 32, 14.5), now)
	if err != nil || s != (Sample{Time: 1.25, Distance: 32, Speed: 14.5, Received: now}) {
		t.Fatal(s, err)
	}
	for _, bad := range [][]byte{{1}, make([]byte, 260), make([]byte, 265), packet(1, 2, float32(math.NaN()))} {
		if _, err := Decode(bad, now); err == nil {
			t.Fatal("accepted malformed packet", len(bad))
		}
	}
}
func TestDemo(t *testing.T) {
	now := time.Now()
	start := DemoSample(0, now)
	if start.Time != 0 || start.Distance != 0 {
		t.Fatal(start)
	}
	before := DemoSample(250, now)
	stopped := DemoSample(265, now)
	if before.Distance <= 0 || before.Distance != stopped.Distance || stopped.Speed != 0 || before.Time >= stopped.Time {
		t.Fatal(before, stopped)
	}
	if DemoSample(0, now) != start || DemoSample(600, now) != DemoSample(800, now) {
		t.Fatal("restart or finish")
	}
}
func TestCaptureReplay(t *testing.T) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sender, err := net.Dial("udp4", conn.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	var capture bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var live, replayed []Sample
	for _, b := range [][]byte{packet(0, 0, 0), {1, 2}, packet(1, 3, 4)} {
		if _, err := sender.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	err = receive(ctx, conn, &capture, func(s Sample) {
		live = append(live, s)
		if len(live) == 2 {
			cancel()
		}
	})
	if err != context.Canceled {
		t.Fatal(err)
	}
	if err := Replay(context.Background(), &capture, func(s Sample) { replayed = append(replayed, s) }); err != nil {
		t.Fatal(err)
	}
	for i := range live {
		live[i].Received = time.Time{}
		replayed[i].Received = time.Time{}
	}
	if !reflect.DeepEqual(live, replayed) {
		t.Fatal(live, replayed)
	}
}
