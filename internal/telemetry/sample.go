package telemetry

import "time"

// Sample is one frame in stage seconds, metres and metres per second.
type Sample struct {
	Time     float64   `json:"time"`
	Distance float64   `json:"distance"`
	Speed    float64   `json:"speed"`
	Received time.Time `json:"received"`
}
