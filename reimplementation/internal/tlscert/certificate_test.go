package tlscert

import (
	"testing"

	"github.com/research/specter-reimplementation/internal/domain"
)

func TestGenerateAndParseCertificateMaterial(t *testing.T) {
	request := domain.GenerateCertificateRequest{Name: "listener-cert", CommonName: "listener.lab", SANs: []string{"listener.lab", "127.0.0.1"}, ValidDays: 30}
	generated, certificatePEM, privateKeyPEM, err := Generate(request)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(request.Name, certificatePEM, privateKeyPEM)
	if err != nil {
		t.Fatal(err)
	}
	if generated.FingerprintSHA256 == "" || parsed.FingerprintSHA256 != generated.FingerprintSHA256 || !parsed.HasPrivateKey {
		t.Fatalf("unexpected metadata: %#v", parsed)
	}
}
