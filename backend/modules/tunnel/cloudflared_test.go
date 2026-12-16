package tunnel

import (
	"testing"
	"time"
)

func TestRetryBackoff(t *testing.T) {
	var d time.Duration
	for _, seconds := range []int{5, 10, 20, 40, 80, 160, 300, 300} {
		d = nextRetryDelay(d)
		if d != time.Duration(seconds)*time.Second {
			t.Fatalf("got %v, want %ds", d, seconds)
		}
	}
}
