package listener

import "testing"

func TestListenerPort(t *testing.T) {
	tests := []struct {
		prefix string
		port   int
		valid  bool
	}{
		{"https://gateway.test:8443/", 8443, true},
		{"https://gateway.test/", 443, true},
		{"http://gateway.test:8443/", 0, false},
		{"https://gateway.test:8443/path/", 0, false},
	}
	for _, test := range tests {
		port, err := listenerPort(test.prefix)
		if (err == nil) != test.valid || port != test.port {
			t.Fatalf("listenerPort(%q)=(%d,%v)", test.prefix, port, err)
		}
	}
}
