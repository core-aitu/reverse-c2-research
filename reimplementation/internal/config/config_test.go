package config

import "testing"

func TestRejectsInvalidPublicListenerURL(t *testing.T) {
	t.Setenv("SPECTER_JWT_SECRET", "01234567890123456789012345678901")
	t.Setenv("SPECTER_AGENT_PUBLIC_URL", "https://gateway.test:70000")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid port error")
	}
	t.Setenv("SPECTER_AGENT_PUBLIC_URL", "https://gateway.test:0")
	if _, err := Load(); err == nil {
		t.Fatal("expected zero port error")
	}
	t.Setenv("SPECTER_AGENT_PUBLIC_URL", "http://gateway.test:8443")
	if _, err := Load(); err == nil {
		t.Fatal("expected non-https scheme error")
	}
}

func TestAcceptsAnyValidPublicListenerPort(t *testing.T) {
	t.Setenv("SPECTER_JWT_SECRET", "01234567890123456789012345678901")
	for _, rawURL := range []string{
		"https://gateway.test",
		"https://gateway.test:443/",
		"https://gateway.test:9000/",
		"https://gateway.test:65535",
	} {
		t.Setenv("SPECTER_AGENT_PUBLIC_URL", rawURL)
		if _, err := Load(); err != nil {
			t.Fatalf("Load(%q): %v", rawURL, err)
		}
	}
}

func TestBootstrapPasswordSyncIsOptIn(t *testing.T) {
	t.Setenv("SPECTER_JWT_SECRET", "01234567890123456789012345678901")
	t.Setenv("SPECTER_SYNC_BOOTSTRAP_ADMIN_PASSWORD", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SyncBootstrapPassword {
		t.Fatal("bootstrap password sync must be opt-in outside Compose")
	}
	t.Setenv("SPECTER_SYNC_BOOTSTRAP_ADMIN_PASSWORD", "true")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.SyncBootstrapPassword {
		t.Fatal("expected explicit bootstrap password sync")
	}
}
