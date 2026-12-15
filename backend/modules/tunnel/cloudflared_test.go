package tunnel

import (
	"testing"
	"time"
)

func TestRetryBackoff(t *testing.T) {
	var d time.Duration
	for _, seconds := range []int{30, 60, 120, 240, 300, 300} {
		d = nextRetryDelay(d)
		if d != time.Duration(seconds)*time.Second {
			t.Fatalf("got %v, want %ds", d, seconds)
		}
	}
}
