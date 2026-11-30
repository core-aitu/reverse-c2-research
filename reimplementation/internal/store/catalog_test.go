package store

import "testing"

func TestNonEmptyLineCount(t *testing.T) {
	if got := nonEmptyLineCount("alpha\n\n beta \r\ngamma\n"); got != 3 {
		t.Fatalf("expected 3 entries, got %d", got)
	}
}

func TestListenerValidation(t *testing.T) {
	valid := []struct{ prefix, certificate string }{
		{"https://127.0.0.1:8443/", "runtime-cert"},
		{"https://localhost:8443/", "runtime-cert"},
	}
	for _, value := range valid {
		if err := validateListener(value.prefix, value.certificate); err != nil {
			t.Fatalf("expected valid listener: %v", err)
		}
	}
	invalid := []struct{ prefix, certificate string }{
		{"https://localhost:8443/../admin/", "runtime-cert"},
		{"https://localhost:8443/api/", "runtime-cert"},
		{"https://localhost:8443/", ""},
		{"file:///tmp/socket", ""},
		{"https://user:pass@localhost:8443/", "runtime-cert"},
		{"http://localhost:8080/", "runtime-cert"},
	}
	for _, value := range invalid {
		if err := validateListener(value.prefix, value.certificate); err == nil {
			t.Fatalf("expected invalid listener: %#v", value)
		}
	}
}
