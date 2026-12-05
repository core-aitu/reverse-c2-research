package httpapi

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/research/specter-reimplementation/internal/store"
)

const maxBeaconRelease = 128 << 20

func (s *Server) beaconBuildRoutes() {
	s.mux.Handle("GET /api/beacon-releases", s.protected(http.HandlerFunc(s.beaconReleases)))
	s.mux.Handle("PUT /api/beacon-releases/{version}/{os}/{arch}", s.requireRole("admin", http.HandlerFunc(s.putBeaconRelease)))
	s.mux.Handle("PUT /api/beacon-releases/{id}/assets/{asset}", s.requireRole("admin", http.HandlerFunc(s.putBeaconReleaseAsset)))
}

func (s *Server) beaconReleases(w http.ResponseWriter, r *http.Request) {
	values, err := s.store.BeaconReleases(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) putBeaconRelease(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("version") != implantTemplateVersion || r.PathValue("os") != "windows" || r.PathValue("arch") != "amd64" {
		writeError(w, http.StatusBadRequest, "only 7.0.0-lab/windows/amd64 may be published")
		return
	}
	if r.ContentLength <= 0 || r.ContentLength > maxBeaconRelease {
		writeError(w, http.StatusBadRequest, "beacon release size exceeds policy")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBeaconRelease)
	content, err := io.ReadAll(r.Body)
	if err != nil || int64(len(content)) != r.ContentLength || !validWindowsPE(content) {
		writeError(w, http.StatusBadRequest, "beacon release must be a complete Windows PE executable")
		return
	}
	expected := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Content-SHA256")))
	digest := sha256.Sum256(content)
	actual := hex.EncodeToString(digest[:])
	if expected != "" && (len(expected) != 64 || subtle.ConstantTimeCompare([]byte(expected), []byte(actual)) != 1) {
		writeError(w, http.StatusBadRequest, "X-Content-SHA256 does not match beacon release")
		return
	}
	object, err := s.store.PutObject(r.Context(), "beacon-release", "specter-beacon-windows-amd64.exe", "application/octet-stream", bytes.NewReader(content), int64(len(content)))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	value, err := s.store.RegisterBeaconRelease(r.Context(), newID("release"), implantTemplateVersion, "windows", "amd64", object.ID, true)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r.Context(), principal(r).Username, "BeaconReleasePublished", value.ID, value.Version+"; windows/amd64; "+value.Object.SHA256)
	writeJSON(w, http.StatusCreated, value)
}

func validWindowsPE(content []byte) bool {
	if len(content) < 64 || content[0] != 'M' || content[1] != 'Z' {
		return false
	}
	headerOffset := int64(binary.LittleEndian.Uint32(content[0x3c:0x40]))
	return headerOffset >= 64 && headerOffset <= int64(len(content)-4) &&
		bytes.Equal(content[headerOffset:headerOffset+4], []byte{'P', 'E', 0, 0})
}

func (s *Server) putBeaconReleaseAsset(w http.ResponseWriter, r *http.Request) {
	release, err := s.store.BeaconRelease(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "beacon release not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	asset := r.PathValue("asset")
	limit, kind, name, mediaType := int64(0), "", "", requestMediaType(r)
	switch asset {
	case "sbom":
		limit, kind, name = 16<<20, "beacon-sbom", "specter-beacon.spdx.json"
		if mediaType == "application/octet-stream" {
			mediaType = "application/spdx+json"
		}
	case "checksums":
		limit, kind, name = 4<<20, "beacon-checksums", "SHA256SUMS"
	case "signature":
		limit, kind, name = 4<<20, "beacon-signature", "SHA256SUMS.sig"
	default:
		writeError(w, http.StatusBadRequest, "unsupported beacon release asset")
		return
	}
	if r.ContentLength <= 0 || r.ContentLength > limit {
		writeError(w, http.StatusBadRequest, "beacon release asset size exceeds policy")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	content, err := io.ReadAll(r.Body)
	if err != nil || int64(len(content)) != r.ContentLength {
		writeError(w, http.StatusBadRequest, "beacon release asset is incomplete")
		return
	}
	if asset == "checksums" && !checksumManifestContains(content, release.Object.SHA256, release.Object.Name) {
		writeError(w, http.StatusConflict, "checksum manifest does not reference the release binary")
		return
	}
	if asset == "sbom" {
		var document struct {
			SPDXVersion string `json:"spdxVersion"`
			Name        string `json:"name"`
		}
		if json.Unmarshal(content, &document) != nil || document.SPDXVersion != "SPDX-2.3" || document.Name == "" {
			writeError(w, http.StatusBadRequest, "SBOM must be a valid SPDX 2.3 JSON document")
			return
		}
	}
	object, err := s.store.PutObject(r.Context(), kind, name, mediaType, bytes.NewReader(content), int64(len(content)))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	value, err := s.store.SetBeaconReleaseAsset(r.Context(), release.ID, asset, object.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(r.Context(), principal(r).Username, "BeaconReleaseAssetPublished", release.ID, asset+"; "+object.SHA256)
	writeJSON(w, http.StatusOK, value)
}

func checksumManifestContains(content []byte, expectedDigest, expectedName string) bool {
	expectedDigest = strings.ToLower(expectedDigest)
	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == expectedName && strings.ToLower(fields[0]) == expectedDigest {
			return true
		}
	}
	return false
}
