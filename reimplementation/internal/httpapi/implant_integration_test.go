package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/research/specter-reimplementation/internal/auth"
	"github.com/research/specter-reimplementation/internal/beacon"
	"github.com/research/specter-reimplementation/internal/config"
	"github.com/research/specter-reimplementation/internal/domain"
	"github.com/research/specter-reimplementation/internal/events"
	"github.com/research/specter-reimplementation/internal/objectstore"
	"github.com/research/specter-reimplementation/internal/store"
	"github.com/research/specter-reimplementation/internal/tlscert"
)

func TestImplantProfileBuildAndImmutableDownload(t *testing.T) {
	databaseURL := os.Getenv("SPECTER_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("SPECTER_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	storage, err := store.Open(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer storage.Close()
	if err = storage.Migrate(ctx, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	var objects objectstore.Store = objectstore.NewMemory()
	if endpoint := os.Getenv("SPECTER_TEST_S3_ENDPOINT"); endpoint != "" {
		objects, err = objectstore.NewS3(ctx, objectstore.S3Config{Endpoint: endpoint,
			AccessKey: os.Getenv("SPECTER_TEST_S3_ACCESS_KEY"), SecretKey: os.Getenv("SPECTER_TEST_S3_SECRET_KEY"),
			Bucket: os.Getenv("SPECTER_TEST_S3_BUCKET"), Region: "us-east-1"})
		if err != nil {
			t.Fatal(err)
		}
	}
	storage.AttachObjectStore(objects)

	suffix := fmt.Sprint(time.Now().UnixNano())
	certificateName := "implant-test-" + suffix
	certificate, certificatePEM, privateKeyPEM, err := tlscert.Generate(domain.GenerateCertificateRequest{
		Name: certificateName, CommonName: "127.0.0.1", SANs: []string{"127.0.0.1"}, ValidDays: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = storage.PutCertificateMaterial(ctx, certificate, certificatePEM, privateKeyPEM); err != nil {
		t.Fatalf("certificate setup: %v", err)
	}
	listenerPrefix := fmt.Sprintf("https://127.0.0.1:%d/", 20000+time.Now().UnixNano()%10000)
	if err = storage.EnsureRuntimeListener(ctx, listenerPrefix, certificateName); err != nil {
		t.Fatal(err)
	}
	if err = storage.SetListenerRuntime(ctx, listenerPrefix, "online", ""); err != nil {
		t.Fatal(err)
	}
	release, err := storage.BeaconReleaseByTarget(ctx, implantTemplateVersion, "windows", "amd64")
	if err == nil {
		reader, _, openErr := storage.OpenObject(ctx, release.Object.ID, 0, 0)
		if openErr == nil {
			_ = reader.Close()
		} else {
			err = openErr
		}
	}
	if err != nil {
		template := make([]byte, 1024)
		copy(template, []byte("MZ"))
		binary.LittleEndian.PutUint32(template[0x3c:0x40], 0x80)
		copy(template[0x80:], []byte{'P', 'E', 0, 0})
		object, putErr := storage.PutObject(ctx, "beacon-release", "specter-beacon-windows-amd64.exe",
			"application/vnd.microsoft.portable-executable", bytes.NewReader(template), int64(len(template)))
		if putErr != nil {
			t.Fatal(putErr)
		}
		release, err = storage.RegisterBeaconRelease(ctx, "release-"+suffix, implantTemplateVersion, "windows", "amd64", object.ID, true)
		if err != nil {
			t.Fatal(err)
		}
	}

	const secret = "01234567890123456789012345678901"
	makeHandler := func() http.Handler {
		return New(config.Config{TransferDir: t.TempDir()}, storage, auth.New(storage, secret, time.Minute, time.Hour),
			events.NewHub(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	}
	handler := makeHandler()
	signToken := func(username string, roles ...string) string {
		claims := auth.Claims{Username: username, Roles: roles, Permissions: auth.PermissionsForRoles(roles),
			RegisteredClaims: jwt.RegisteredClaims{Issuer: "specter-reimplementation", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute))}}
		signed, signErr := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
		if signErr != nil {
			t.Fatal(signErr)
		}
		return signed
	}
	token := signToken("operator", "operator")
	adminToken := signToken("admin", "admin")
	doAs := func(bearer, method, path string, body any) *httptest.ResponseRecorder {
		var content io.Reader
		if body != nil {
			encoded, marshalErr := json.Marshal(body)
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			content = bytes.NewReader(encoded)
		}
		request := httptest.NewRequest(method, path, content)
		request.Header.Set("Authorization", "Bearer "+bearer)
		if body != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	do := func(method, path string, body any) *httptest.ResponseRecorder {
		return doAs(token, method, path, body)
	}
	expiredResponse := do(http.MethodPost, "/api/implants", map[string]any{"name": "expired-" + suffix,
		"listenerPrefix": listenerPrefix, "callbackIntervalMs": 1000, "jitterMs": 500, "expiresAt": time.Now().Add(-time.Minute)})
	if expiredResponse.Code != http.StatusCreated {
		t.Fatalf("create expired profile status=%d body=%s", expiredResponse.Code, expiredResponse.Body.String())
	}
	var expired domain.ImplantProfile
	_ = json.Unmarshal(expiredResponse.Body.Bytes(), &expired)
	if response := do(http.MethodPost, "/api/implants/"+expired.ID+"/builds", map[string]string{"target": domain.ImplantTargetWindowsAMD64EXE}); response.Code != http.StatusConflict {
		t.Fatalf("expired build status=%d body=%s", response.Code, response.Body.String())
	}

	profileResponse := do(http.MethodPost, "/api/implants", map[string]any{"name": "win64-" + suffix,
		"listenerPrefix": listenerPrefix, "callbackIntervalMs": 5000, "jitterMs": 2000, "expiresAt": time.Now().Add(time.Hour)})
	if profileResponse.Code != http.StatusCreated {
		t.Fatalf("create profile status=%d body=%s", profileResponse.Code, profileResponse.Body.String())
	}
	var profile domain.ImplantProfile
	if json.Unmarshal(profileResponse.Body.Bytes(), &profile) != nil || profile.ID == "" {
		t.Fatalf("invalid profile response: %s", profileResponse.Body.String())
	}
	failed, err := storage.CreateImplantBuild(ctx, domain.ImplantBuild{ID: "failed-build-" + suffix, ImplantID: profile.ID,
		ReleaseID: release.ID, Target: domain.ImplantTargetWindowsAMD64EXE, ProfileSnapshot: json.RawMessage(`{"name":"failure"}`), CreatedBy: "operator"})
	if err != nil {
		t.Fatal(err)
	}
	failedIdentity := "failed-agent-" + suffix
	_, err = storage.CompleteImplantBuild(ctx, failed.ID, failedIdentity, "failed", "failed-secret-"+suffix,
		json.RawMessage(`{"protocolVersion":1}`), "missing-object-"+suffix, strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64), 1, json.RawMessage(`{"failure":true}`))
	if err == nil {
		t.Fatal("completion with a missing object succeeded")
	}
	if _, authErr := storage.AuthenticateAgent(ctx, "failed-secret-"+suffix); !errors.Is(authErr, store.ErrNotFound) {
		t.Fatalf("failed completion left an identity: %v", authErr)
	}
	if err = storage.FailImplantBuild(ctx, failed.ID, "object persistence failed"); err != nil {
		t.Fatal(err)
	}
	failed, err = storage.ImplantBuild(ctx, failed.ID)
	if err != nil || failed.Status != "failed" || failed.ObjectID != "" || failed.AgentID != "" {
		t.Fatalf("failed build=%#v err=%v", failed, err)
	}
	identitiesBefore, _ := storage.AgentIdentities(ctx)
	if err = storage.SetListenerRuntime(ctx, listenerPrefix, "online", ""); err != nil {
		t.Fatal(err)
	}
	buildResponse := do(http.MethodPost, "/api/implants/"+profile.ID+"/builds", map[string]string{"target": domain.ImplantTargetWindowsAMD64EXE})
	if buildResponse.Code != http.StatusCreated {
		t.Fatalf("build status=%d body=%s", buildResponse.Code, buildResponse.Body.String())
	}
	if strings.Contains(buildResponse.Body.String(), "identityToken") || strings.Contains(buildResponse.Body.String(), "caBundlePEM") {
		t.Fatalf("build DTO leaked a secret: %s", buildResponse.Body.String())
	}
	var build domain.ImplantBuild
	if json.Unmarshal(buildResponse.Body.Bytes(), &build) != nil || build.Status != "ready" || len(build.OutputSHA256) != 64 || len(build.ConfigSHA256) != 64 || len(build.TemplateSHA256) != 64 {
		t.Fatalf("invalid ready build: %s", buildResponse.Body.String())
	}
	var manifest map[string]any
	if json.Unmarshal(build.Manifest, &manifest) != nil || manifest["profile"] == nil || manifest["listener"] == nil ||
		manifest["template"] == nil || manifest["configSha256"] != build.ConfigSHA256 || manifest["outputSha256"] != build.OutputSHA256 ||
		manifest["target"] != domain.ImplantTargetWindowsAMD64EXE || manifest["agentId"] != build.AgentID || manifest["actor"] != "operator" {
		t.Fatalf("incomplete build manifest: %s", build.Manifest)
	}
	identitiesAfter, _ := storage.AgentIdentities(ctx)
	if len(identitiesAfter) != len(identitiesBefore)+1 {
		t.Fatalf("identity delta=%d, want 1", len(identitiesAfter)-len(identitiesBefore))
	}
	provisioned, err := storage.AgentIdentity(ctx, build.AgentID)
	if err != nil || provisioned.SessionState != domain.SessionPending || provisioned.LastCheckin != nil {
		t.Fatalf("provisioned session=%#v err=%v", provisioned, err)
	}
	if err = storage.FailImplantBuild(ctx, build.ID, "must remain ready"); err == nil {
		t.Fatal("terminal implant build was mutable")
	}
	first := do(http.MethodGet, "/api/implant-builds/"+build.ID+"/download", nil)
	if first.Code != http.StatusOK || first.Body.Len() != int(build.OutputSize) {
		t.Fatalf("first download status=%d size=%d", first.Code, first.Body.Len())
	}
	handler = makeHandler()
	second := do(http.MethodGet, "/api/implant-builds/"+build.ID+"/download", nil)
	if second.Code != http.StatusOK || !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) {
		t.Fatalf("repeat download differs: status=%d", second.Code)
	}
	identitiesRepeated, _ := storage.AgentIdentities(ctx)
	if len(identitiesRepeated) != len(identitiesAfter) {
		t.Fatal("repeat download provisioned another identity")
	}
	implantPath := filepath.Join(t.TempDir(), "implant.exe")
	if err = os.WriteFile(implantPath, first.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	launch, found, err := beacon.LoadEmbeddedLaunchConfig(implantPath)
	if err != nil || !found {
		t.Fatalf("load embedded launch config: found=%v err=%v", found, err)
	}
	liveListener := httptest.NewTLSServer(handler)
	defer liveListener.Close()
	if err = storage.EnsureRuntimeListener(ctx, liveListener.URL+"/", certificateName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = storage.DeleteListener(context.Background(), liveListener.URL+"/")
	})
	if err = storage.SetListenerRuntime(ctx, liveListener.URL+"/", "online", ""); err != nil {
		t.Fatal(err)
	}
	liveCert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: liveListener.Certificate().Raw})
	beaconClient, err := beacon.New(beacon.Config{
		Endpoint: liveListener.URL, IdentityToken: launch.IdentityToken, AgentID: launch.AgentID, Name: launch.Name,
		MemoryState: launch.MemoryState, CABundlePEM: liveCert, Interval: 100 * time.Millisecond, JitterConfigured: true,
		BatchSize: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	beaconCtx, cancelBeacon := context.WithCancel(ctx)
	beaconDone := make(chan error, 1)
	go func() { beaconDone <- beaconClient.Run(beaconCtx) }()
	waitFor(t, integrationStepTimeout, func() bool {
		session, sessionErr := storage.AgentIdentity(ctx, build.AgentID)
		return sessionErr == nil && session.SessionState == domain.SessionActive && session.LastCheckin != nil
	})
	cancelBeacon()
	if runErr := <-beaconDone; runErr != nil && !errors.Is(runErr, context.Canceled) {
		t.Fatalf("embedded beacon exited with error: %v", runErr)
	}
	if err = storage.SetListenerRuntime(ctx, listenerPrefix, "online", ""); err != nil {
		t.Fatal(err)
	}
	responses := make(chan *httptest.ResponseRecorder, 2)
	start := make(chan struct{})
	var wait sync.WaitGroup
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			request := httptest.NewRequest(http.MethodPost, "/api/implants/"+profile.ID+"/builds",
				strings.NewReader(`{"target":"windows-amd64-exe"}`))
			request.Header.Set("Authorization", "Bearer "+token)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			responses <- response
		}()
	}
	close(start)
	wait.Wait()
	close(responses)
	buildIDs := map[string]bool{}
	for response := range responses {
		if response.Code != http.StatusCreated {
			t.Fatalf("concurrent build status=%d body=%s", response.Code, response.Body.String())
		}
		var concurrentBuild domain.ImplantBuild
		if json.Unmarshal(response.Body.Bytes(), &concurrentBuild) != nil || concurrentBuild.ID == "" || buildIDs[concurrentBuild.ID] {
			t.Fatalf("invalid concurrent build: %s", response.Body.String())
		}
		buildIDs[concurrentBuild.ID] = true
	}
	identitiesConcurrent, _ := storage.AgentIdentities(ctx)
	if len(identitiesConcurrent) != len(identitiesAfter)+2 {
		t.Fatalf("concurrent identity delta=%d, want 2", len(identitiesConcurrent)-len(identitiesAfter))
	}
	orphan, err := storage.PutObject(ctx, "implant-build", "interrupted.exe", "application/octet-stream",
		strings.NewReader("interrupted-build"), int64(len("interrupted-build")))
	if err != nil {
		t.Fatal(err)
	}
	interrupted, err := storage.CreateImplantBuild(ctx, domain.ImplantBuild{ID: "interrupted-build-" + suffix,
		ImplantID: profile.ID, ReleaseID: release.ID, Target: domain.ImplantTargetWindowsAMD64EXE,
		ProfileSnapshot: json.RawMessage(`{"name":"interrupted"}`), CreatedBy: "operator"})
	if err != nil {
		t.Fatal(err)
	}
	if recovered, recoverErr := storage.RecoverImplantBuilds(ctx); recoverErr != nil || recovered < 1 {
		t.Fatalf("recovered=%d err=%v", recovered, recoverErr)
	}
	interrupted, err = storage.ImplantBuild(ctx, interrupted.ID)
	if err != nil || interrupted.Status != "failed" || interrupted.Error == "" {
		t.Fatalf("interrupted build=%#v err=%v", interrupted, err)
	}
	if _, err = storage.ObjectInfo(ctx, orphan.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("orphaned object metadata remains: %v", err)
	}
	if removed, drainErr := storage.DrainObjectGC(ctx, 100); drainErr != nil || removed < 1 {
		t.Fatalf("GC removed=%d err=%v", removed, drainErr)
	}
	if response := doAs(adminToken, http.MethodDelete, "/api/Listeners", listenerPrefix); response.Code != http.StatusConflict {
		t.Fatalf("active profile listener delete status=%d body=%s", response.Code, response.Body.String())
	}
	if response := do(http.MethodDelete, "/api/implants/"+expired.ID, nil); response.Code != http.StatusOK {
		t.Fatalf("delete expired profile status=%d body=%s", response.Code, response.Body.String())
	}
	if response := do(http.MethodDelete, "/api/implants/"+profile.ID, nil); response.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body.String())
	}
	if response := do(http.MethodGet, "/api/implants/"+profile.ID+"/builds", nil); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), build.ID) {
		t.Fatalf("history after delete status=%d body=%s", response.Code, response.Body.String())
	}
	if response := doAs(adminToken, http.MethodDelete, "/api/Listeners", listenerPrefix); response.Code != http.StatusOK {
		t.Fatalf("soft-deleted profile listener delete status=%d body=%s", response.Code, response.Body.String())
	}
	if deletedProfile, deletedErr := storage.ImplantProfile(ctx, profile.ID, true); deletedErr != nil || deletedProfile.ListenerPrefix != "" {
		t.Fatalf("deleted profile after listener delete=%#v err=%v", deletedProfile, deletedErr)
	}
}
