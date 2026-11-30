package beacon

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEmbeddedLaunchConfigRoundTrip(t *testing.T) {
	value := LaunchConfig{
		Endpoint: "https://192.0.2.10:8443", IdentityToken: "provisioned-identity",
		AgentID: "agent-1", Name: "windows-lab", MemoryState: true,
		CABundlePEM: "-----BEGIN CERTIFICATE-----\nfixture\n-----END CERTIFICATE-----\n", Interval: "5s",
	}
	overlay, err := EncodeEmbeddedLaunchConfig(value)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "beacon.exe")
	if err = os.WriteFile(path, append([]byte("MZ-fixture-binary"), overlay...), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, found, err := LoadEmbeddedLaunchConfig(path)
	if err != nil || !found {
		t.Fatalf("load embedded config: found=%v err=%v", found, err)
	}
	if loaded != value {
		t.Fatalf("embedded config mismatch: %#v", loaded)
	}
}

func TestEmbeddedLaunchConfigDetectsTampering(t *testing.T) {
	overlay, err := EncodeEmbeddedLaunchConfig(LaunchConfig{Endpoint: "https://192.0.2.10:8443", EnrollmentToken: "one-use", Interval: "5s"})
	if err != nil {
		t.Fatal(err)
	}
	overlay[0] ^= 0xff
	path := filepath.Join(t.TempDir(), "beacon.exe")
	if err = os.WriteFile(path, append([]byte("MZ"), overlay...), 0o600); err != nil {
		t.Fatal(err)
	}
	_, found, err := LoadEmbeddedLaunchConfig(path)
	if !found || err == nil {
		t.Fatalf("tampered config was not rejected: found=%v err=%v", found, err)
	}
}

func TestEmbeddedLaunchConfigMayBeAbsent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beacon.exe")
	if err := os.WriteFile(path, []byte("MZ-plain-release"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, found, err := LoadEmbeddedLaunchConfig(path)
	if err != nil || found {
		t.Fatalf("plain executable result: found=%v err=%v", found, err)
	}
}
