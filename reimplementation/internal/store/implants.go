package store

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/research/specter-reimplementation/internal/domain"
)

var (
	ErrInvalidImplantProfile = errors.New("invalid implant profile")
	ErrImplantProfileExists  = errors.New("implant profile name already exists")
)

const implantProfileColumns = `p.id,p.name,COALESCE(p.listener_prefix,''),p.callback_interval_ms,p.jitter_ms,p.expires_at,
	p.created_by,p.created_at,p.updated_at,p.deleted_at,
	(SELECT count(*) FROM app_beacon_builds b WHERE b.implant_id=p.id),
	(SELECT max(b.completed_at) FROM app_beacon_builds b WHERE b.implant_id=p.id AND b.status='ready')`

func scanImplantProfile(row pgx.Row) (domain.ImplantProfile, error) {
	var value domain.ImplantProfile
	err := row.Scan(&value.ID, &value.Name, &value.ListenerPrefix, &value.CallbackIntervalMS, &value.JitterMS,
		&value.ExpiresAt, &value.CreatedBy, &value.CreatedAt, &value.UpdatedAt, &value.DeletedAt,
		&value.BuildCount, &value.LastBuiltAt)
	return value, err
}

func validateImplantProfile(value domain.ImplantProfile) error {
	value.Name = strings.TrimSpace(value.Name)
	nameLength := utf8.RuneCountInString(value.Name)
	if value.ID == "" || !utf8.ValidString(value.Name) || nameLength < 3 || nameLength > 64 || value.ListenerPrefix == "" ||
		value.CallbackIntervalMS < 1000 || value.CallbackIntervalMS > int64(24*time.Hour/time.Millisecond) ||
		value.JitterMS < 0 || value.JitterMS > value.CallbackIntervalMS/2 || value.CreatedBy == "" {
		return ErrInvalidImplantProfile
	}
	return nil
}

func (s *Store) CreateImplantProfile(ctx context.Context, value domain.ImplantProfile) (domain.ImplantProfile, error) {
	value.Name = strings.TrimSpace(value.Name)
	if err := validateImplantProfile(value); err != nil {
		return domain.ImplantProfile{}, err
	}
	_, err := s.Listener(ctx, value.ListenerPrefix)
	if errors.Is(err, ErrNotFound) {
		return domain.ImplantProfile{}, ErrNotFound
	} else if err != nil {
		return domain.ImplantProfile{}, err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO app_implant_profiles
		(id,name,listener_prefix,callback_interval_ms,jitter_ms,expires_at,created_by)
		VALUES($1,$2,$3,$4,$5,$6,$7)`,
		value.ID, value.Name, value.ListenerPrefix, value.CallbackIntervalMS, value.JitterMS, value.ExpiresAt, value.CreatedBy)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ImplantProfile{}, ErrImplantProfileExists
		}
		return domain.ImplantProfile{}, err
	}
	return s.ImplantProfile(ctx, value.ID, false)
}

func (s *Store) UpdateImplantProfile(ctx context.Context, value domain.ImplantProfile) (domain.ImplantProfile, error) {
	value.Name = strings.TrimSpace(value.Name)
	if err := validateImplantProfile(value); err != nil {
		return domain.ImplantProfile{}, err
	}
	_, err := s.Listener(ctx, value.ListenerPrefix)
	if errors.Is(err, ErrNotFound) {
		return domain.ImplantProfile{}, ErrNotFound
	} else if err != nil {
		return domain.ImplantProfile{}, err
	}
	command, err := s.pool.Exec(ctx, `UPDATE app_implant_profiles SET
		name=$2,listener_prefix=$3,callback_interval_ms=$4,jitter_ms=$5,expires_at=$6,updated_at=now()
		WHERE id=$1 AND deleted_at IS NULL`,
		value.ID, value.Name, value.ListenerPrefix, value.CallbackIntervalMS, value.JitterMS, value.ExpiresAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ImplantProfile{}, ErrImplantProfileExists
		}
		return domain.ImplantProfile{}, err
	}
	if command.RowsAffected() == 0 {
		return domain.ImplantProfile{}, ErrNotFound
	}
	return s.ImplantProfile(ctx, value.ID, false)
}

func (s *Store) ImplantProfiles(ctx context.Context) ([]domain.ImplantProfile, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+implantProfileColumns+` FROM app_implant_profiles p
		WHERE p.deleted_at IS NULL ORDER BY p.updated_at DESC,p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []domain.ImplantProfile{}
	for rows.Next() {
		value, scanErr := scanImplantProfile(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (s *Store) ImplantProfile(ctx context.Context, id string, includeDeleted bool) (domain.ImplantProfile, error) {
	query := `SELECT ` + implantProfileColumns + ` FROM app_implant_profiles p WHERE p.id=$1`
	if !includeDeleted {
		query += ` AND p.deleted_at IS NULL`
	}
	value, err := scanImplantProfile(s.pool.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ImplantProfile{}, ErrNotFound
	}
	return value, err
}

func (s *Store) DeleteImplantProfile(ctx context.Context, id string) (domain.ImplantProfile, error) {
	command, err := s.pool.Exec(ctx, `UPDATE app_implant_profiles SET deleted_at=now(),updated_at=now()
		WHERE id=$1 AND deleted_at IS NULL`, id)
	if err != nil {
		return domain.ImplantProfile{}, err
	}
	if command.RowsAffected() == 0 {
		return domain.ImplantProfile{}, ErrNotFound
	}
	return s.ImplantProfile(ctx, id, true)
}

const implantBuildColumns = `id,implant_id,release_id,target,status,COALESCE(agent_id,''),COALESCE(object_id,''),
	template_sha256,config_sha256,output_sha256,output_size,profile_snapshot,manifest,error,created_by,created_at,completed_at`

func scanImplantBuild(row pgx.Row) (domain.ImplantBuild, error) {
	var value domain.ImplantBuild
	err := row.Scan(&value.ID, &value.ImplantID, &value.ReleaseID, &value.Target, &value.Status, &value.AgentID,
		&value.ObjectID, &value.TemplateSHA256, &value.ConfigSHA256, &value.OutputSHA256, &value.OutputSize,
		&value.ProfileSnapshot, &value.Manifest, &value.Error, &value.CreatedBy, &value.CreatedAt, &value.CompletedAt)
	return value, err
}

func (s *Store) CreateImplantBuild(ctx context.Context, value domain.ImplantBuild) (domain.ImplantBuild, error) {
	if value.ID == "" || value.ImplantID == "" || value.ReleaseID == "" || value.Target != domain.ImplantTargetWindowsAMD64EXE ||
		value.CreatedBy == "" || !json.Valid(value.ProfileSnapshot) {
		return domain.ImplantBuild{}, errors.New("invalid implant build")
	}
	return scanImplantBuild(s.pool.QueryRow(ctx, `INSERT INTO app_beacon_builds
		(id,implant_id,release_id,target,status,profile_snapshot,created_by)
		VALUES($1,$2,$3,$4,'building',$5,$6) RETURNING `+implantBuildColumns,
		value.ID, value.ImplantID, value.ReleaseID, value.Target, value.ProfileSnapshot, value.CreatedBy))
}

func (s *Store) CompleteImplantBuild(ctx context.Context, buildID, agentID, agentName, identity string,
	metadata json.RawMessage, objectID, templateDigest, configDigest, outputDigest string, outputSize int64,
	manifest json.RawMessage) (domain.ImplantBuild, error) {
	if buildID == "" || agentID == "" || identity == "" || objectID == "" || outputSize < 1 ||
		!validSHA256(templateDigest) || !validSHA256(configDigest) || !validSHA256(outputDigest) ||
		!json.Valid(metadata) || !json.Valid(manifest) {
		return domain.ImplantBuild{}, errors.New("invalid completed implant build")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.ImplantBuild{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `INSERT INTO app_agent_identities(id,name,identity_hash,metadata) VALUES($1,$2,$3,$4)`,
		agentID, agentName, tokenDigest(identity), metadata); err != nil {
		return domain.ImplantBuild{}, err
	}
	command, err := tx.Exec(ctx, `UPDATE app_beacon_builds SET status='ready',agent_id=$2,object_id=$3,
		template_sha256=$4,config_sha256=$5,output_sha256=$6,output_size=$7,manifest=$8,error='',completed_at=now()
		WHERE id=$1 AND status='building'`, buildID, agentID, objectID, templateDigest, configDigest, outputDigest, outputSize, manifest)
	if err != nil {
		return domain.ImplantBuild{}, err
	}
	if command.RowsAffected() != 1 {
		return domain.ImplantBuild{}, ErrNotFound
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.ImplantBuild{}, err
	}
	return s.ImplantBuild(ctx, buildID)
}

func validSHA256(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 32
}

func (s *Store) FailImplantBuild(ctx context.Context, id, message string) error {
	message = strings.TrimSpace(message)
	if len(message) > 2048 {
		message = message[:2048]
	}
	if message == "" {
		message = "implant build failed"
	}
	command, err := s.pool.Exec(ctx, `UPDATE app_beacon_builds SET status='failed',error=$2,completed_at=now()
		WHERE id=$1 AND status='building'`, id, message)
	if err == nil && command.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) ImplantBuild(ctx context.Context, id string) (domain.ImplantBuild, error) {
	value, err := scanImplantBuild(s.pool.QueryRow(ctx, `SELECT `+implantBuildColumns+` FROM app_beacon_builds WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ImplantBuild{}, ErrNotFound
	}
	return value, err
}

func (s *Store) ImplantBuilds(ctx context.Context, implantID string) ([]domain.ImplantBuild, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+implantBuildColumns+` FROM app_beacon_builds
		WHERE implant_id=$1 ORDER BY created_at DESC,id`, implantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []domain.ImplantBuild{}
	for rows.Next() {
		value, scanErr := scanImplantBuild(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

// RecoverImplantBuilds closes synchronous builds interrupted by a server stop
// and queues any artifact that was persisted but never attached to a ready build.
func (s *Store) RecoverImplantBuilds(ctx context.Context) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `INSERT INTO app_object_gc_queue(object_key)
		SELECT o.object_key FROM app_objects o
		WHERE o.kind='implant-build'
		  AND NOT EXISTS (SELECT 1 FROM app_beacon_builds b WHERE b.object_id=o.id AND b.status='ready')
		ON CONFLICT DO NOTHING`); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM app_objects o
		WHERE o.kind='implant-build'
		  AND NOT EXISTS (SELECT 1 FROM app_beacon_builds b WHERE b.object_id=o.id AND b.status='ready')`); err != nil {
		return 0, err
	}
	command, err := tx.Exec(ctx, `UPDATE app_beacon_builds SET status='failed',
		error='implant build interrupted by server restart',completed_at=now()
		WHERE status='building'`)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return command.RowsAffected(), nil
}
