package httpapi

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/research/specter-reimplementation/internal/domain"
)

func TestReadBinaryBodyLimitsInput(t *testing.T) {
	request := httptest.NewRequest("PUT", "http://example.test/upload", strings.NewReader("12345"))
	response := httptest.NewRecorder()
	if _, ok := readBinaryBody(response, request, 4); ok || response.Code != 413 {
		t.Fatalf("oversized body was not rejected: status=%d", response.Code)
	}

	request = httptest.NewRequest("PUT", "http://example.test/upload", strings.NewReader("data"))
	response = httptest.NewRecorder()
	content, ok := readBinaryBody(response, request, 4)
	if !ok || string(content) != "data" {
		t.Fatalf("valid body was rejected: ok=%v content=%q", ok, content)
	}
}

func TestWindowsTemplateRequiresPEHeader(t *testing.T) {
	valid := make([]byte, 256)
	copy(valid, []byte("MZ"))
	binary.LittleEndian.PutUint32(valid[0x3c:0x40], 0x80)
	copy(valid[0x80:], []byte{'P', 'E', 0, 0})
	if !validWindowsPE(valid) {
		t.Fatal("valid PE header rejected")
	}
	for _, content := range [][]byte{nil, []byte("MZ"), make([]byte, 256), append([]byte(nil), valid[:0x80]...)} {
		if validWindowsPE(content) {
			t.Fatalf("invalid PE accepted: %d bytes", len(content))
		}
	}
}

func TestReleasePublicationIsLimitedToTheWin64Template(t *testing.T) {
	for _, target := range []struct{ version, os, arch string }{
		{version: "8.0.0-lab", os: "windows", arch: "amd64"},
		{version: implantTemplateVersion, os: "linux", arch: "amd64"},
		{version: implantTemplateVersion, os: "windows", arch: "arm64"},
	} {
		request := httptest.NewRequest(http.MethodPut, "/api/beacon-releases/invalid", strings.NewReader("MZ"))
		request.SetPathValue("version", target.version)
		request.SetPathValue("os", target.os)
		request.SetPathValue("arch", target.arch)
		response := httptest.NewRecorder()
		new(Server).putBeaconRelease(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("target %s/%s/%s status=%d", target.version, target.os, target.arch, response.Code)
		}
	}
}

func TestRequestMediaTypeAndVersionString(t *testing.T) {
	request := httptest.NewRequest("PUT", "http://example.test/upload", nil)
	request.Header.Set("Content-Type", "application/zip; charset=binary")
	if value := requestMediaType(request); value != "application/zip" {
		t.Fatalf("unexpected media type: %s", value)
	}
	if value := versionString(domain.SerializableVersion{Major: 7, Minor: 0, Build: 1, Revision: 42}); value != "7.0.1.42" {
		t.Fatalf("unexpected version: %s", value)
	}
}

func TestChecksumManifestRequiresExactBinaryEntry(t *testing.T) {
	digest := strings.Repeat("a", 64)
	valid := []byte(digest + "  specter-beacon-windows-amd64.exe\n")
	if !checksumManifestContains(valid, digest, "specter-beacon-windows-amd64.exe") {
		t.Fatal("valid checksum entry rejected")
	}
	for _, content := range [][]byte{
		[]byte("prefix" + digest + "suffix"),
		[]byte(digest + "  another-file\n"),
		[]byte(strings.Repeat("b", 64) + "  specter-beacon-windows-amd64.exe\n"),
	} {
		if checksumManifestContains(content, digest, "specter-beacon-windows-amd64.exe") {
			t.Fatalf("invalid checksum manifest accepted: %q", content)
		}
	}
}
