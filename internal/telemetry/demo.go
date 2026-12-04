package telemetry

import (
	"context"
	"time"
)

const DemoInterval = 100 * time.Millisecond
const DemoDuration = 60 * time.Second

// DemoSample is a reproducible drive: accelerate, coast, stop, then drive
// the second section. Holding the final sample allows a manual finish.
func DemoSample(tick int, received time.Time) Sample {
	t := float64(max(0, min(tick, int(DemoDuration/DemoInterval)))) / 10
	s := Sample{Received: received, Time: t}
	switch {
	case t < 5:
		s.Speed = 4 * t
		s.Distance = 2 * t * t
	case t < 23:
		s.Speed = 20
		s.Distance = 50 + 20*(t-5)
	case t < 28:
		s.Distance = 410
	case t < 58:
		s.Speed = 24
		s.Distance = 410 + 24*(t-28)
	default:
		u := t - 58
		s.Speed = 24 - 12*u
		s.Distance = 1130 + 24*u - 6*u*u
	}
	return s
}

func RunDemo(ctx context.Context, emit func(Sample)) error {
	ticker := time.NewTicker(DemoInterval)
	defer ticker.Stop()
	tick := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		emit(DemoSample(tick, time.Now()))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		tick = min(tick+1, int(DemoDuration/DemoInterval))
	}
}
