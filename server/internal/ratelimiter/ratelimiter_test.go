package ratelimiter

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "192.0.2.10:1234"

	if got := ClientIP(request, false); got != "192.0.2.10" {
		t.Fatalf("expected remote address, got %q", got)
	}

	request.Header.Set("X-Forwarded-For", "203.0.113.7, 192.0.2.10")
	if got := ClientIP(request, false); got != "192.0.2.10" {
		t.Fatalf("expected proxy header to be ignored, got %q", got)
	}
	if got := ClientIP(request, true); got != "203.0.113.7" {
		t.Fatalf("expected first forwarded address, got %q", got)
	}

	request.RemoteAddr = "not-a-host-port"
	if got := ClientIP(request, false); got != "not-a-host-port" {
		t.Fatalf("expected raw remote address fallback, got %q", got)
	}
}
