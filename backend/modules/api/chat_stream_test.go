package api

import (
	"code-proxy/modules/provider"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamInterrupt(t *testing.T) {
	w := httptest.NewRecorder()
	events := make(chan provider.Event, 2)
	events <- provider.Event{Type: "text", Text: "partial"}
	events <- provider.Event{Type: "error", Text: "internal failure"}
	close(events)
	streamResponse(w, events, "test", "test")
	body := w.Body.String()
	if !w.Flushed || !strings.Contains(body, "partial") || !strings.Contains(body, "server_error") || strings.Contains(body, "[DONE]") || strings.Contains(body, "internal failure") {
		t.Fatal(body)
	}
}

func TestStreamFinishOnce(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		w := httptest.NewRecorder()
		events := make(chan provider.Event, 1)
		if explicit {
			events <- provider.Event{Type: "done"}
		}
		close(events)
		streamResponse(w, events, "test", "test")
		body := w.Body.String()
		if strings.Count(body, "[DONE]") != 1 || strings.Count(body, "finish_reason\":\"stop\"") != 1 || strings.Contains(body, "(no response)") == explicit {
			t.Fatal(body)
		}
	}
}
