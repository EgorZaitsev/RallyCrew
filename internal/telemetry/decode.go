package telemetry

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"
)

// Decode reads Codemasters extradata=3, using the lap clock (not session
// uptime). Field offsets agree with ErlerPhilipp/dr2_logger's udp_data.py.
func Decode(packet []byte, received time.Time) (Sample, error) {
	if len(packet) != 264 {
		return Sample{}, fmt.Errorf("ожидался пакет DR2 extradata=3 (264 байта), получено %d", len(packet))
	}
	field := func(i int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(packet[i:]))) }
	s := Sample{Time: field(4), Distance: field(8), Speed: field(28), Received: received}
	for _, v := range []float64{s.Time, s.Distance, s.Speed} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return Sample{}, fmt.Errorf("неконечное число в телеметрии")
		}
	}
	if s.Time < 0 || s.Speed < 0 {
		return Sample{}, fmt.Errorf("отрицательная скорость или время этапа")
	}
	// A car waiting behind the start line may have a negative distance.
	s.Distance = max(0, s.Distance)
	return s, nil
}
