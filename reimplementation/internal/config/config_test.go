package config

import "testing"

func TestRejectsPublicListenerOutsideRuntimeRange(t *testing.T) {
	t.Setenv("SPECTER_JWT_SECRET", "01234567890123456789012345678901")
	t.Setenv("SPECTER_AGENT_PORT_MIN", "8443")
	t.Setenv("SPECTER_AGENT_PORT_MAX", "8453")
	t.Setenv("SPECTER_AGENT_PUBLIC_URL", "https://gateway.test:9000")
	if _, err := Load(); err == nil {
		t.Fatal("expected public listener range validation error")
	}
}

func TestAcceptsPublicListenerInsideRuntimeRange(t *testing.T) {
	t.Setenv("SPECTER_JWT_SECRET", "01234567890123456789012345678901")
	t.Setenv("SPECTER_AGENT_PORT_MIN", "8443")
	t.Setenv("SPECTER_AGENT_PORT_MAX", "8453")
	t.Setenv("SPECTER_AGENT_PUBLIC_URL", "https://gateway.test:8444/")
	if _, err := Load(); err != nil {
		t.Fatal(err)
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
