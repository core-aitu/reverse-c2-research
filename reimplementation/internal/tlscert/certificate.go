package tlscert

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"strings"
	"time"

	"github.com/research/specter-reimplementation/internal/domain"
)

func Generate(request domain.GenerateCertificateRequest) (domain.CertificateInfo, []byte, []byte, error) {
	if !validName(request.Name) || strings.TrimSpace(request.CommonName) == "" || len(request.CommonName) > 253 {
		return domain.CertificateInfo{}, nil, nil, errors.New("invalid certificate name or common name")
	}
	if request.ValidDays == 0 {
		request.ValidDays = 365
	}
	if request.ValidDays < 1 || request.ValidDays > 3650 || len(request.SANs) > 64 {
		return domain.CertificateInfo{}, nil, nil, errors.New("certificate validity or SAN count exceeds policy")
	}
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return domain.CertificateInfo{}, nil, nil, err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return domain.CertificateInfo{}, nil, nil, err
	}
	now := time.Now().UTC().Add(-5 * time.Minute)
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: request.CommonName, Organization: []string{"Specter Lab"}},
		NotBefore:    now, NotAfter: now.Add(time.Duration(request.ValidDays) * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, IsCA: true,
	}
	seen := map[string]bool{}
	for _, raw := range append([]string{request.CommonName}, request.SANs...) {
		value := strings.TrimSpace(raw)
		if value == "" || len(value) > 253 || seen[value] {
			continue
		}
		seen[value] = true
		if ip := net.ParseIP(value); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, value)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return domain.CertificateInfo{}, nil, nil, err
	}
	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	privateKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	info := metadata(request.Name, template, der)
	return info, certificatePEM, privateKeyPEM, nil
}

func Parse(name string, certificatePEM, privateKeyPEM []byte) (domain.CertificateInfo, error) {
	if !validName(name) || len(certificatePEM) == 0 || len(privateKeyPEM) == 0 {
		return domain.CertificateInfo{}, errors.New("certificate name and PEM material are required")
	}
	pair, err := tls.X509KeyPair(certificatePEM, privateKeyPEM)
	if err != nil || len(pair.Certificate) == 0 {
		return domain.CertificateInfo{}, errors.New("certificate and private key do not form a valid pair")
	}
	certificate, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return domain.CertificateInfo{}, errors.New("invalid X.509 certificate")
	}
	if time.Now().After(certificate.NotAfter) {
		return domain.CertificateInfo{}, errors.New("certificate has expired")
	}
	return metadata(name, certificate, pair.Certificate[0]), nil
}

func metadata(name string, certificate *x509.Certificate, der []byte) domain.CertificateInfo {
	digest := sha256.Sum256(der)
	first := func(values []string) string {
		if len(values) > 0 {
			return values[0]
		}
		return ""
	}
	return domain.CertificateInfo{
		Name: name, Country: first(certificate.Subject.Country), State: first(certificate.Subject.Province),
		Locality: first(certificate.Subject.Locality), Organization: first(certificate.Subject.Organization),
		OrganizationalUnit: first(certificate.Subject.OrganizationalUnit), CommonName: certificate.Subject.CommonName,
		Start: certificate.NotBefore.UTC(), End: certificate.NotAfter.UTC(), FingerprintSHA256: hex.EncodeToString(digest[:]), HasPrivateKey: true,
	}
}

func validName(value string) bool {
	if len(value) < 1 || len(value) > 128 {
		return false
	}
	for _, character := range value {
		if !(character == '.' || character == '_' || character == '-' || character >= '0' && character <= '9' || character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z') {
			return false
		}
	}
	return true
}
