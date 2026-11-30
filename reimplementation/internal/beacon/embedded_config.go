package beacon

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
)

var embeddedConfigMagic = [16]byte{'S', 'P', 'E', 'C', 'T', 'E', 'R', '-', 'C', 'F', 'G', '-', 'V', '1', 0, 0}

const embeddedConfigFooterSize = sha256.Size + 8 + len(embeddedConfigMagic)

// EncodeEmbeddedLaunchConfig returns a PE overlay containing a bounded launch
// configuration, its digest, length and a versioned footer marker.
func EncodeEmbeddedLaunchConfig(value LaunchConfig) ([]byte, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(payload) == 0 || len(payload) > maxLaunchConfigSize {
		return nil, errors.New("embedded launch config exceeds policy")
	}
	digest := sha256.Sum256(payload)
	overlay := make([]byte, 0, len(payload)+embeddedConfigFooterSize)
	overlay = append(overlay, payload...)
	overlay = append(overlay, digest[:]...)
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
	overlay = append(overlay, size[:]...)
	overlay = append(overlay, embeddedConfigMagic[:]...)
	return overlay, nil
}

// LoadEmbeddedLaunchConfig reads a configuration appended to an executable.
// A missing marker is not an error and preserves normal CLI/config-file use.
func LoadEmbeddedLaunchConfig(path string) (LaunchConfig, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return LaunchConfig{}, false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return LaunchConfig{}, false, err
	}
	footerSize := int64(embeddedConfigFooterSize)
	if info.Size() < footerSize {
		return LaunchConfig{}, false, nil
	}
	footer := make([]byte, embeddedConfigFooterSize)
	if _, err = file.ReadAt(footer, info.Size()-footerSize); err != nil {
		return LaunchConfig{}, false, err
	}
	magicOffset := sha256.Size + 8
	if string(footer[magicOffset:]) != string(embeddedConfigMagic[:]) {
		return LaunchConfig{}, false, nil
	}
	size := binary.BigEndian.Uint64(footer[sha256.Size:magicOffset])
	if size == 0 || size > maxLaunchConfigSize || int64(size)+footerSize > info.Size() {
		return LaunchConfig{}, true, errors.New("embedded launch config has an invalid length")
	}
	payload := make([]byte, int(size))
	if _, err = file.ReadAt(payload, info.Size()-footerSize-int64(size)); err != nil && !errors.Is(err, io.EOF) {
		return LaunchConfig{}, true, err
	}
	defer clear(payload)
	digest := sha256.Sum256(payload)
	if string(digest[:]) != string(footer[:sha256.Size]) {
		return LaunchConfig{}, true, errors.New("embedded launch config digest mismatch")
	}
	value, err := decodeLaunchConfig(payload)
	return value, true, err
}
