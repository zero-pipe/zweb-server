package infra

import "testing"

func TestTCPAddress(t *testing.T) {
	cases := []struct {
		raw      string
		useSSL   bool
		expected string
	}{
		{"192.168.1.10:9000", false, "192.168.1.10:9000"},
		{"192.168.1.10:9000", true, "192.168.1.10:9000"},
		{"s3.example.com", true, "s3.example.com:443"},
		{"s3.example.com", false, "s3.example.com:80"},
		{"http://minio.local:9000/path", false, "minio.local:9000"},
		{"", false, ""},
	}
	for _, c := range cases {
		if got := tcpAddress(c.raw, c.useSSL, 80, 443); got != c.expected {
			t.Errorf("tcpAddress(%q, ssl=%v) = %q, want %q", c.raw, c.useSSL, got, c.expected)
		}
	}
}

func TestMQTTAddress(t *testing.T) {
	cases := []struct {
		raw      string
		expected string
	}{
		{"tcp://10.0.0.5:1883", "10.0.0.5:1883"},
		{"ssl://broker.example.com", "broker.example.com:8883"},
		{"mqtts://broker.example.com:9883", "broker.example.com:9883"},
		{"broker.example.com", "broker.example.com:1883"},
		{"tcp://broker/path", "broker:1883"},
		{"", ""},
	}
	for _, c := range cases {
		if got := mqttAddress(c.raw); got != c.expected {
			t.Errorf("mqttAddress(%q) = %q, want %q", c.raw, got, c.expected)
		}
	}
}
