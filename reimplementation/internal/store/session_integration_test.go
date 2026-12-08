package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/research/specter-reimplementation/internal/domain"
)

func TestSessionLifecycleAndIdempotentTermination(t *testing.T) {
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

	var simulatorSessions, simulatorTasks any
	if err = storage.pool.QueryRow(ctx, `SELECT to_regclass('app_agent_sessions')::text,to_regclass('app_agent_tasks')::text`).Scan(&simulatorSessions, &simulatorTasks); err != nil {
		t.Fatal(err)
	}
	if simulatorSessions != nil || simulatorTasks != nil {
		t.Fatalf("simulator tables remain: sessions=%v tasks=%v", simulatorSessions, simulatorTasks)
	}

	suffix := fmt.Sprint(time.Now().UnixNano())
	sessionID := "session-lifecycle-" + suffix
	t.Cleanup(func() {
		_, _ = storage.pool.Exec(context.Background(), `DELETE FROM app_agent_identities WHERE id=$1`, sessionID)
	})
	token := "enrollment-" + suffix
	if err = storage.CreateAgentEnrollment(ctx, "enroll-"+suffix, token, "operator", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	metadata := json.RawMessage(`{"protocolVersion":1,"capabilities":["echo"],"intervalMs":5000}`)
	session, err := storage.EnrollAgent(ctx, token, sessionID, "implant", "identity-"+suffix, metadata)
	if err != nil {
		t.Fatal(err)
	}
	if session.SessionState != domain.SessionPending || session.LastCheckin != nil {
		t.Fatalf("new session=%#v", session)
	}

	session, err = storage.UpdateSessionMetadata(ctx, sessionID, "workstation", "owned test host")
	if err != nil || session.Nickname != "workstation" || session.Notes != "owned test host" {
		t.Fatalf("metadata session=%#v err=%v", session, err)
	}
	if err = storage.AdvanceAgentCheckin(ctx, sessionID, 1, 0); err != nil {
		t.Fatal(err)
	}
	session, err = storage.AgentIdentity(ctx, sessionID)
	if err != nil || session.SessionState != domain.SessionActive || session.LastCheckin == nil {
		t.Fatalf("active session=%#v err=%v", session, err)
	}

	deadline := time.Now().Add(time.Minute)
	for index := range 2 {
		_, err = storage.CreateGatewayTask(ctx, domain.GatewayTask{
			ID: fmt.Sprintf("session-task-%d-%s", index, suffix), AgentID: sessionID,
			Version: 1, IdempotencyKey: fmt.Sprintf("session-idempotency-%d-%s", index, suffix),
			Kind: "echo", Payload: json.RawMessage(`{"value":"test"}`), Deadline: deadline, TimeoutMS: 1000,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	type result struct {
		session domain.AgentIdentity
		changed bool
		err     error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	var wait sync.WaitGroup
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			value, changed, terminateErr := storage.TerminateSession(ctx, sessionID, "operator")
			results <- result{session: value, changed: changed, err: terminateErr}
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	changes := 0
	var terminatedAt time.Time
	for outcome := range results {
		if outcome.err != nil {
			t.Fatal(outcome.err)
		}
		if outcome.changed {
			changes++
		}
		if outcome.session.SessionState != domain.SessionTerminated || outcome.session.TerminatedAt == nil || outcome.session.TerminatedBy != "operator" || outcome.session.Enabled {
			t.Fatalf("terminated session=%#v", outcome.session)
		}
		if terminatedAt.IsZero() {
			terminatedAt = *outcome.session.TerminatedAt
		} else if !terminatedAt.Equal(*outcome.session.TerminatedAt) {
			t.Fatalf("termination timestamp changed: %v != %v", terminatedAt, outcome.session.TerminatedAt)
		}
	}
	if changes != 1 {
		t.Fatalf("termination transitions=%d, want 1", changes)
	}

	tasks, err := storage.GatewayTasks(ctx, sessionID)
	if err != nil || len(tasks) != 2 {
		t.Fatalf("tasks=%d err=%v", len(tasks), err)
	}
	for _, task := range tasks {
		if task.Status != domain.TaskCancelled || task.ErrorCode != "session_terminated" {
			t.Fatalf("task after termination=%#v", task)
		}
	}
	if _, err = storage.AuthenticateAgent(ctx, "identity-"+suffix); !errors.Is(err, ErrNotFound) {
		t.Fatalf("terminated identity authenticated: %v", err)
	}
	_, err = storage.CreateGatewayTask(ctx, domain.GatewayTask{
		ID: "post-termination-" + suffix, AgentID: sessionID, Version: 1,
		IdempotencyKey: "post-termination-" + suffix, Kind: "echo",
		Payload: json.RawMessage(`{"value":"test"}`), Deadline: time.Now().Add(time.Minute), TimeoutMS: 1000,
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("task accepted for terminated session: %v", err)
	}
	listed, err := storage.AgentIdentities(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, value := range listed {
		if value.ID == sessionID {
			found = value.SessionState == domain.SessionTerminated
		}
	}
	if !found {
		t.Fatal("terminated session was not retained in history")
	}

	raceID := "session-race-" + suffix
	t.Cleanup(func() {
		_, _ = storage.pool.Exec(context.Background(), `DELETE FROM app_agent_identities WHERE id=$1`, raceID)
	})
	if _, err = storage.ProvisionAgent(ctx, raceID, "race", "race-identity-"+suffix, metadata); err != nil {
		t.Fatal(err)
	}
	if err = storage.AdvanceAgentCheckin(ctx, raceID, 1, 0); err != nil {
		t.Fatal(err)
	}
	start = make(chan struct{})
	errorsSeen := make(chan error, 2)
	wait.Add(2)
	go func() {
		defer wait.Done()
		<-start
		if checkinErr := storage.AdvanceAgentCheckin(ctx, raceID, 2, 0); checkinErr != nil && !errors.Is(checkinErr, ErrNotFound) {
			errorsSeen <- checkinErr
		}
	}()
	go func() {
		defer wait.Done()
		<-start
		_, _, terminateErr := storage.TerminateSession(ctx, raceID, "operator")
		if terminateErr != nil {
			errorsSeen <- terminateErr
		}
	}()
	close(start)
	wait.Wait()
	close(errorsSeen)
	for raceErr := range errorsSeen {
		t.Fatal(raceErr)
	}
	raceSession, err := storage.AgentIdentity(ctx, raceID)
	if err != nil || raceSession.SessionState != domain.SessionTerminated {
		t.Fatalf("check-in/termination race session=%#v err=%v", raceSession, err)
	}
	if err = storage.DeleteSession(ctx, raceID, "operator"); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err = storage.AgentIdentity(ctx, raceID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted session remained queryable: %v", err)
	}
	if err = storage.DeleteSession(ctx, raceID, "operator"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting already-deleted session, got: %v", err)
	}
}
