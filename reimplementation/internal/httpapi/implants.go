package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/research/specter-reimplementation/internal/auth"
	"github.com/research/specter-reimplementation/internal/beacon"
	"github.com/research/specter-reimplementation/internal/domain"
	"github.com/research/specter-reimplementation/internal/store"
)

const implantTemplateVersion = "7.0.0-lab"

type implantProfileRequest struct {
	Name               string     `json:"name"`
	ListenerPrefix     string     `json:"listenerPrefix"`
	CallbackIntervalMS int64      `json:"callbackIntervalMs"`
	JitterMS           int64      `json:"jitterMs"`
	ExpiresAt          *time.Time `json:"expiresAt"`
}

func (s *Server) implantRoutes() {
	s.mux.Handle("GET /api/implants", s.requirePermission(auth.PermissionImplantsRead, http.HandlerFunc(s.implantProfiles)))
	s.mux.Handle("POST /api/implants", s.requirePermission(auth.PermissionImplantsGenerate, http.HandlerFunc(s.createImplantProfile)))
	s.mux.Handle("PUT /api/implants/{id}", s.requirePermission(auth.PermissionImplantsGenerate, http.HandlerFunc(s.updateImplantProfile)))
	s.mux.Handle("DELETE /api/implants/{id}", s.requirePermission(auth.PermissionImplantsGenerate, http.HandlerFunc(s.deleteImplantProfile)))
	s.mux.Handle("GET /api/implants/{id}/builds", s.requirePermission(auth.PermissionImplantsRead, http.HandlerFunc(s.implantBuilds)))
	s.mux.Handle("POST /api/implants/{id}/builds", s.requirePermission(auth.PermissionImplantsGenerate, http.HandlerFunc(s.createImplantBuild)))
	s.mux.Handle("GET /api/implant-builds/{id}/download", s.requirePermission(auth.PermissionImplantsRead, http.HandlerFunc(s.downloadImplantBuild)))
	s.mux.Handle("GET /api/implant-template", s.requirePermission(auth.PermissionImplantsRead, http.HandlerFunc(s.implantTemplate)))
}

func (s *Server) implantProfiles(w http.ResponseWriter, r *http.Request) {
	values, err := s.store.ImplantProfiles(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func profileFromRequest(id, creator string, request implantProfileRequest) domain.ImplantProfile {
	return domain.ImplantProfile{ID: id, Name: request.Name, ListenerPrefix: request.ListenerPrefix,
		CallbackIntervalMS: request.CallbackIntervalMS, JitterMS: request.JitterMS,
		ExpiresAt: request.ExpiresAt, CreatedBy: creator}
}

func (s *Server) createImplantProfile(w http.ResponseWriter, r *http.Request) {
	var request implantProfileRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	value, err := s.store.CreateImplantProfile(r.Context(), profileFromRequest(newID("implant"), principal(r).Username, request))
	if !s.writeImplantProfileError(w, err) {
		return
	}
	s.audit(r.Context(), principal(r).Username, "ImplantProfileCreated", value.ID, value.Name)
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) updateImplantProfile(w http.ResponseWriter, r *http.Request) {
	var request implantProfileRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	current, err := s.store.ImplantProfile(r.Context(), r.PathValue("id"), false)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "implant profile not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	value, err := s.store.UpdateImplantProfile(r.Context(), profileFromRequest(current.ID, current.CreatedBy, request))
	if !s.writeImplantProfileError(w, err) {
		return
	}
	s.audit(r.Context(), principal(r).Username, "ImplantProfileUpdated", value.ID, value.Name)
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) writeImplantProfileError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return true
	}
	switch {
	case errors.Is(err, store.ErrInvalidImplantProfile):
		writeError(w, http.StatusBadRequest, "implant profile settings are invalid")
	case errors.Is(err, store.ErrImplantProfileExists):
		writeError(w, http.StatusConflict, "implant profile name already exists")
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusBadRequest, "callback listener not found")
	default:
		s.internalError(w, err)
	}
	return false
}

func (s *Server) deleteImplantProfile(w http.ResponseWriter, r *http.Request) {
	value, err := s.store.DeleteImplantProfile(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "implant profile not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(r.Context(), principal(r).Username, "ImplantProfileDeleted", value.ID, value.Name)
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) implantBuilds(w http.ResponseWriter, r *http.Request) {
	if _, err := s.store.ImplantProfile(r.Context(), r.PathValue("id"), true); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "implant profile not found")
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	values, err := s.store.ImplantBuilds(r.Context(), r.PathValue("id"))
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) implantTemplate(w http.ResponseWriter, r *http.Request) {
	view := domain.ImplantTemplateView{Version: implantTemplateVersion, Target: domain.ImplantTargetWindowsAMD64EXE}
	release, err := s.store.BeaconReleaseByTarget(r.Context(), implantTemplateVersion, "windows", "amd64")
	if err == nil {
		end := min(release.Object.Size, 1<<20) - 1
		reader, _, openErr := s.store.OpenObject(r.Context(), release.Object.ID, 0, end)
		if openErr == nil {
			header, readErr := io.ReadAll(reader)
			closeErr := reader.Close()
			if readErr == nil && closeErr == nil && validWindowsPE(header) {
				view.Ready, view.SHA256, view.Size = true, release.Object.SHA256, release.Object.Size
			}
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) createImplantBuild(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Target string `json:"target"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Target != domain.ImplantTargetWindowsAMD64EXE {
		writeError(w, http.StatusBadRequest, "target must be windows-amd64-exe")
		return
	}
	profile, err := s.store.ImplantProfile(r.Context(), r.PathValue("id"), false)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "implant profile not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	now := time.Now().UTC()
	if profile.ExpiresAt != nil && !profile.ExpiresAt.After(now) {
		writeError(w, http.StatusConflict, "implant profile has expired")
		return
	}
	listener, err := s.store.Listener(r.Context(), profile.ListenerPrefix)
	if err != nil || !listener.Enabled || !listener.Runtime {
		writeError(w, http.StatusConflict, "selected callback listener is not online")
		return
	}
	certificatePEM, _, err := s.store.CertificateMaterial(r.Context(), listener.CertificateName)
	if err != nil {
		writeError(w, http.StatusConflict, "selected listener certificate is unavailable")
		return
	}
	certificate, err := s.store.Certificate(r.Context(), listener.CertificateName)
	if err != nil {
		writeError(w, http.StatusConflict, "selected listener certificate is unavailable")
		return
	}
	release, err := s.store.BeaconReleaseByTarget(r.Context(), implantTemplateVersion, "windows", "amd64")
	if err != nil {
		writeError(w, http.StatusConflict, "Windows x64 EXE template is unavailable")
		return
	}
	if s.cfg.RequireSignedReleases && !release.Signed {
		writeError(w, http.StatusConflict, "template signature is required")
		return
	}
	templateReader, _, err := s.store.OpenObject(r.Context(), release.Object.ID, 0, -1)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Windows x64 EXE template object is unavailable")
		return
	}
	template, readErr := io.ReadAll(io.LimitReader(templateReader, maxBeaconRelease+1))
	closeErr := templateReader.Close()
	if readErr != nil || closeErr != nil || len(template) > maxBeaconRelease || !validWindowsPE(template) {
		writeError(w, http.StatusServiceUnavailable, "Windows x64 EXE template object is invalid")
		return
	}
	actor := principal(r).Username
	snapshot, _ := json.Marshal(map[string]any{"id": profile.ID, "name": profile.Name,
		"listenerPrefix": profile.ListenerPrefix, "callbackIntervalMs": profile.CallbackIntervalMS,
		"jitterMs": profile.JitterMS, "expiresAt": profile.ExpiresAt})
	build, err := s.store.CreateImplantBuild(r.Context(), domain.ImplantBuild{ID: newID("implant_build"),
		ImplantID: profile.ID, ReleaseID: release.ID, Target: request.Target, ProfileSnapshot: snapshot, CreatedBy: actor})
	if err != nil {
		s.internalError(w, err)
		return
	}
	fail := func(cause error) {
		compensationContext, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Second)
		defer cancel()
		_ = s.store.FailImplantBuild(compensationContext, build.ID, cause.Error())
		s.audit(compensationContext, actor, "ImplantBuildFailed", build.ID, cause.Error())
	}
	identity, err := secureToken()
	if err != nil {
		fail(err)
		s.internalError(w, err)
		return
	}
	agentID := newID("agent")
	config := beacon.LaunchConfig{Endpoint: strings.TrimRight(listener.Prefix, "/"), IdentityToken: identity,
		AgentID: agentID, Name: profile.Name, MemoryState: true, CABundlePEM: string(certificatePEM),
		Interval: (time.Duration(profile.CallbackIntervalMS) * time.Millisecond).String(),
		Jitter:   (time.Duration(profile.JitterMS) * time.Millisecond).String(), ExpiresAt: profile.ExpiresAt}
	configJSON, _ := json.Marshal(config)
	overlay, err := beacon.EncodeEmbeddedLaunchConfig(config)
	if err != nil {
		fail(err)
		s.internalError(w, err)
		return
	}
	output := append(append(make([]byte, 0, len(template)+len(overlay)), template...), overlay...)
	configDigest, outputDigest := sha256.Sum256(configJSON), sha256.Sum256(output)
	configHash, outputHash := hex.EncodeToString(configDigest[:]), hex.EncodeToString(outputDigest[:])
	manifest, _ := json.Marshal(map[string]any{"schemaVersion": 1, "buildId": build.ID,
		"profile": json.RawMessage(snapshot), "listener": map[string]any{"endpoint": listener.Prefix,
			"certificateFingerprintSha256": certificate.FingerprintSHA256},
		"template":     map[string]any{"version": implantTemplateVersion, "sha256": release.Object.SHA256},
		"configSha256": configHash, "outputSha256": outputHash, "outputSize": len(output),
		"target": request.Target, "agentId": agentID, "actor": actor, "createdAt": now})
	object, err := s.store.PutObject(r.Context(), "implant-build", profile.Name+"-"+build.ID+".exe",
		"application/vnd.microsoft.portable-executable", bytes.NewReader(output), int64(len(output)))
	if err != nil {
		fail(err)
		writeError(w, http.StatusServiceUnavailable, "implant artifact storage failed")
		return
	}
	metadata, _ := json.Marshal(map[string]any{"build": implantTemplateVersion, "protocolVersion": 1,
		"capabilities": []string{"echo", "exec", "file-download", "shell:cmd", "shell:powershell", "sleep", "system-info"},
		"architecture": "amd64", "os": "windows", "intervalMs": profile.CallbackIntervalMS,
		"jitterMs": profile.JitterMS, "expiresAt": profile.ExpiresAt, "provisioned": true})
	ready, err := s.store.CompleteImplantBuild(r.Context(), build.ID, agentID, profile.Name, identity, metadata,
		object.ID, release.Object.SHA256, configHash, outputHash, int64(len(output)), manifest)
	if err != nil {
		compensationContext, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Second)
		_ = s.store.DeleteObject(compensationContext, object.ID)
		cancel()
		fail(err)
		s.internalError(w, err)
		return
	}
	s.audit(r.Context(), actor, "ImplantBuildCreated", ready.ID, profile.Name+"; "+outputHash)
	writeJSON(w, http.StatusCreated, ready)
}

func (s *Server) downloadImplantBuild(w http.ResponseWriter, r *http.Request) {
	build, err := s.store.ImplantBuild(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "implant build not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	if build.Status != "ready" {
		writeError(w, http.StatusConflict, "implant build is not ready")
		return
	}
	reader, object, err := s.store.OpenObject(r.Context(), build.ObjectID, 0, -1)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "implant artifact is unavailable")
		return
	}
	defer reader.Close()
	if object.Kind != "implant-build" || object.SHA256 != build.OutputSHA256 || object.Size != build.OutputSize {
		writeError(w, http.StatusServiceUnavailable, "implant artifact metadata is inconsistent")
		return
	}
	profile, _ := s.store.ImplantProfile(r.Context(), build.ImplantID, true)
	w.Header().Set("Content-Type", "application/vnd.microsoft.portable-executable")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeDownloadName(profile.Name+"-"+build.ID+".exe")))
	w.Header().Set("Content-Length", strconv.FormatInt(object.Size, 10))
	w.Header().Set("X-Content-SHA256", object.SHA256)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if _, err = io.Copy(w, reader); err != nil {
		s.log.Error("implant artifact stream failed", "build", build.ID, "error", err)
	}
}
