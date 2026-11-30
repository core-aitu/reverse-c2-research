package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/research/specter-reimplementation/internal/domain"
	"github.com/research/specter-reimplementation/internal/gateway"
	"github.com/research/specter-reimplementation/internal/store"
)

type scriptRunRequest struct {
	AgentID     string            `json:"agentId"`
	Interpreter string            `json:"interpreter"`
	WordlistID  int64             `json:"wordlistId"`
	Variables   map[string]string `json:"variables"`
}

func (s *Server) runScript(w http.ResponseWriter, r *http.Request) {
	var request scriptRunRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	identifier := r.PathValue("identifier")
	values, err := s.queueStoredScript(r.Context(), identifier, request, principal(r).Username)
	if err != nil {
		writeOperationError(w, err)
		return
	}
	s.audit(r.Context(), principal(r).Username, "ScriptQueued", identifier, request.AgentID+"; tasks="+strconv.Itoa(len(values)))
	writeJSON(w, http.StatusAccepted, values)
}

func (s *Server) runScriptCompatibility(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Identifier string `json:"identifier"`
		scriptRunRequest
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	values, err := s.queueStoredScript(r.Context(), request.Identifier, request.scriptRunRequest, principal(r).Username)
	if err != nil {
		writeOperationError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, values)
}

func (s *Server) queueStoredScript(ctx context.Context, identifier string, request scriptRunRequest, requestedBy string) ([]domain.GatewayTaskOperationalView, error) {
	script, err := s.store.Script(ctx, identifier)
	if err != nil || !script.Enabled || strings.TrimSpace(script.ScriptBlock) == "" {
		return nil, errors.New("enabled executable script not found")
	}
	if request.Interpreter == "" {
		request.Interpreter = "powershell"
	}
	commands := []string{expandVariables(script.ScriptBlock, request.Variables)}
	if request.WordlistID > 0 {
		wordlist, wordlistErr := s.store.Wordlist(ctx, request.WordlistID)
		if wordlistErr != nil {
			return nil, errors.New("wordlist not found")
		}
		entries := nonEmptyEntries(wordlist.Content, 100)
		if len(entries) == 0 {
			return nil, errors.New("wordlist contains no entries")
		}
		commands = commands[:0]
		for index, entry := range entries {
			command := expandVariables(script.ScriptBlock, request.Variables)
			command = strings.ReplaceAll(command, "{{ENTRY}}", entry)
			command = strings.ReplaceAll(command, "{{INDEX}}", strconv.Itoa(index))
			commands = append(commands, command)
		}
	}
	values := make([]domain.GatewayTaskOperationalView, 0, len(commands))
	for index, command := range commands {
		value, queueErr := s.queueShellTask(ctx, request.AgentID, request.Interpreter, command, requestedBy, fmt.Sprintf("script-%s-%d", identifier, index))
		if queueErr != nil {
			return nil, queueErr
		}
		values = append(values, operationalGatewayTask(value))
	}
	return values, nil
}

func (s *Server) runModule(w http.ResponseWriter, r *http.Request) {
	var request struct{ AgentID, Command string }
	if !decodeJSON(w, r, &request) {
		return
	}
	content, _, err := s.store.ModuleContent(r.Context(), r.PathValue("name"))
	if err != nil {
		writeOperationError(w, errors.New("module not found"))
		return
	}
	if strings.TrimSpace(request.Command) == "" {
		writeError(w, http.StatusBadRequest, "module command is required")
		return
	}
	command := string(content) + "\n" + request.Command
	task, err := s.queueShellTask(r.Context(), request.AgentID, "powershell", command, principal(r).Username, "module-"+r.PathValue("name"))
	if err != nil {
		writeOperationError(w, err)
		return
	}
	s.audit(r.Context(), principal(r).Username, "ModuleQueued", r.PathValue("name"), request.AgentID+"; task="+task.ID)
	writeJSON(w, http.StatusAccepted, operationalGatewayTask(task))
}

func (s *Server) runNotebook(w http.ResponseWriter, r *http.Request) {
	var request struct {
		AgentID string `json:"agentId"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	notebook, err := s.store.Notebook(r.Context(), r.PathValue("notebookId"))
	if err != nil {
		writeOperationError(w, errors.New("workflow not found"))
		return
	}
	values := []domain.GatewayTaskOperationalView{}
	for index, raw := range notebook.Cells {
		var cell struct{ Type, Contents string }
		if json.Unmarshal(raw, &cell) != nil || cell.Type != "code" || strings.TrimSpace(cell.Contents) == "" {
			continue
		}
		task, queueErr := s.queueShellTask(r.Context(), request.AgentID, "powershell", cell.Contents, principal(r).Username, fmt.Sprintf("workflow-%s-%d", notebook.NotebookID, index))
		if queueErr != nil {
			writeOperationError(w, queueErr)
			return
		}
		values = append(values, operationalGatewayTask(task))
	}
	if len(values) == 0 {
		writeError(w, http.StatusBadRequest, "workflow has no executable code cells")
		return
	}
	s.audit(r.Context(), principal(r).Username, "WorkflowQueued", notebook.NotebookID, request.AgentID+"; tasks="+strconv.Itoa(len(values)))
	writeJSON(w, http.StatusAccepted, values)
}

func (s *Server) queueShellTask(ctx context.Context, agentID, interpreter, command, requestedBy, keyPrefix string) (domain.GatewayTask, error) {
	task, err := newShellTask(agentID, interpreter, command, keyPrefix, time.Now().UTC())
	if err != nil {
		return domain.GatewayTask{}, err
	}
	identity, err := s.store.AgentIdentity(ctx, agentID)
	if err != nil || !identity.Enabled || identity.RevokedAt != nil {
		return domain.GatewayTask{}, errors.New("enabled beacon session not found")
	}
	var metadata struct {
		Capabilities []string `json:"capabilities"`
	}
	if json.Unmarshal(identity.Metadata, &metadata) != nil || !supportsTask(metadata.Capabilities, "shell", task.Payload) {
		return domain.GatewayTask{}, errors.New("beacon does not support the selected interpreter")
	}
	task, err = s.store.CreateGatewayTask(ctx, task)
	if err == nil {
		s.audit(ctx, requestedBy, "AgentTaskQueued", task.ID, task.AgentID+"; source="+keyPrefix)
	}
	return task, err
}

func newShellTask(agentID, interpreter, command, keyPrefix string, now time.Time) (domain.GatewayTask, error) {
	if agentID == "" || len(command) == 0 || len(command) > gateway.MaxTaskSize/2 {
		return domain.GatewayTask{}, errors.New("agent and bounded command are required")
	}
	payload, _ := json.Marshal(map[string]string{"interpreter": interpreter, "command": command})
	idempotencyKey := keyPrefix + "-" + newID("run")
	if len(idempotencyKey) > 128 {
		idempotencyKey = idempotencyKey[:128]
	}
	return domain.GatewayTask{ID: newID("task"), AgentID: agentID, Version: gateway.CommandTaskEnvelopeVersion, IdempotencyKey: idempotencyKey, Kind: "shell", Payload: payload, Deadline: now.Add(10 * time.Minute), TimeoutMS: int64(5 * time.Minute / time.Millisecond)}, nil
}

func expandVariables(content string, values map[string]string) string {
	for key, value := range values {
		content = strings.ReplaceAll(content, "{{"+key+"}}", value)
	}
	return content
}

func nonEmptyEntries(content string, limit int) []string {
	values := []string{}
	for _, line := range strings.Split(content, "\n") {
		if value := strings.TrimSpace(line); value != "" {
			values = append(values, value)
			if len(values) == limit {
				break
			}
		}
	}
	return values
}

func writeOperationError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, store.ErrNotFound) {
		status = http.StatusNotFound
	}
	writeError(w, status, err.Error())
}
