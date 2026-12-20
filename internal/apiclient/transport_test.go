package apiclient

import (
	"net/http"
	"testing"
	"time"
)

func TestNewUsesExplicitTransport(t *testing.T) {
	c, err := New("https://api.example.com", Options{})
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := c.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transporte = %T", c.http.Transport)
	}
	if tr.MaxIdleConnsPerHost != 32 || tr.MaxIdleConns != 100 {
		t.Fatalf("idle conns = %d/%d", tr.MaxIdleConnsPerHost, tr.MaxIdleConns)
	}
	if tr.IdleConnTimeout != 90*time.Second {
		t.Fatalf("idle timeout = %v", tr.IdleConnTimeout)
	}
	if tr.TLSHandshakeTimeout != 10*time.Second || tr.ResponseHeaderTimeout != 60*time.Second {
		t.Fatalf("timeouts = %v/%v", tr.TLSHandshakeTimeout, tr.ResponseHeaderTimeout)
	}
}

func TestNewRespectsCustomHTTPClient(t *testing.T) {
	custom := &http.Client{Timeout: time.Second}
	c, err := New("https://api.example.com", Options{HTTPClient: custom})
	if err != nil {
		t.Fatal(err)
	}
	if c.http != custom {
		t.Fatal("se reemplazó el HTTPClient del llamador")
	}
}
