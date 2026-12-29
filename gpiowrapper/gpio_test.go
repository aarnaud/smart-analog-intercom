package gpiowrapper

import (
	"github.com/warthog618/go-gpiocdev"
	"testing"
	"time"
)

func TestNotifyReportsOnePressPerInterval(t *testing.T) {
	out := make(chan bool, 1)
	handler := notify(out)
	for _, step := range []struct {
		at   time.Duration
		want int
	}{{0, 1}, {time.Millisecond, 0}, {1900 * time.Millisecond, 0}, {2 * time.Second, 1}} {
		handler(gpiocdev.LineEvent{Timestamp: step.at})
		if len(out) != step.want {
			t.Fatalf("at %s: got %d signals, want %d", step.at, len(out), step.want)
		}
		for len(out) > 0 {
			<-out
		}
	}
}
