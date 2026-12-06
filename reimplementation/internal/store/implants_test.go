package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/research/specter-reimplementation/internal/domain"
)

func TestImplantProfileIntervalAndJitterBounds(t *testing.T) {
	valid := domain.ImplantProfile{ID: "implant-test", Name: "implant-test", ListenerPrefix: "https://127.0.0.1:8443/",
		CallbackIntervalMS: 1000, JitterMS: 500, CreatedBy: "operator"}
	if err := validateImplantProfile(valid); err != nil {
		t.Fatalf("valid boundary rejected: %v", err)
	}
	for name, mutate := range map[string]func(*domain.ImplantProfile){
		"interval below one second": func(value *domain.ImplantProfile) { value.CallbackIntervalMS = 999 },
		"interval above one day":    func(value *domain.ImplantProfile) { value.CallbackIntervalMS = 86400001 },
		"negative jitter":           func(value *domain.ImplantProfile) { value.JitterMS = -1 },
		"jitter above half":         func(value *domain.ImplantProfile) { value.JitterMS = 501 },
	} {
		t.Run(name, func(t *testing.T) {
			value := valid
			mutate(&value)
			if err := validateImplantProfile(value); err == nil {
				t.Fatal("invalid profile accepted")
			}
		})
	}
}

func TestImplantMigrationEnforcesSingleTemplateAndRemovesPipelineSeed(t *testing.T) {
	databaseURL := os.Getenv("SPECTER_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("SPECTER_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	storage, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer storage.Close()
	if err = storage.Migrate(ctx, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	var invalidReleases, pipelineSeed int
	if err = storage.pool.QueryRow(ctx, `SELECT count(*) FROM app_beacon_releases
		WHERE version <> '7.0.0-lab' OR os <> 'windows' OR architecture <> 'amd64'`).Scan(&invalidReleases); err != nil {
		t.Fatal(err)
	}
	if err = storage.pool.QueryRow(ctx, `SELECT count(*) FROM app_pipeline_definitions WHERE id='windows-direct'`).Scan(&pipelineSeed); err != nil {
		t.Fatal(err)
	}
	if invalidReleases != 0 || pipelineSeed != 0 {
		t.Fatalf("invalid releases=%d pipeline seed=%d", invalidReleases, pipelineSeed)
	}
	_, err = storage.pool.Exec(ctx, `INSERT INTO app_beacon_releases(id,version,os,architecture,object_id)
		SELECT 'invalid-release-test','8.0.0-lab','windows','amd64',id FROM app_objects LIMIT 1`)
	if err == nil {
		t.Fatal("database accepted an unsupported implant template")
	}
}
