// Package project_context persists the complete raw AI session owned by each
// project. It stores only ordered provider messages, sanitizes tool rounds on
// every load, and derives the browser projection.
package project_context

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// maxTextChars bounds user, assistant, and tool content length.
const maxTextChars = 20000

// maxArgumentsChars bounds tool call arguments length.
const maxArgumentsChars = 8000

// ContextMessage is one ordered raw provider message. Role is one of "user",
// "assistant", or "tool": user/assistant carry Content, assistant may carry
// ToolCalls, and tool carries Content plus ToolCallID and Name.
type ContextMessage struct {
	ID         string            `json:"id,omitempty"`
	Role       string            `json:"role"`
	Content    *string           `json:"content,omitempty"`
	ToolCalls  []ContextToolCall `json:"tool_calls,omitempty"`
	ToolCallID string            `json:"tool_call_id,omitempty"`
	Name       string            `json:"name,omitempty"`
}

// ContextToolCall is one assistant tool invocation.
type ContextToolCall struct {
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ProjectContext is the ordered raw provider session for one project. It
// contains no browser correlation, presentation, outcome, failure, or
// timestamp metadata.
type ProjectContext struct {
	Messages []ContextMessage `json:"messages"`
}

// ProjectContextResponse is the browser projection of a project context.
type ProjectContextResponse struct {
	Version  int64                    `json:"version"`
	Messages []ContextMessageResponse `json:"messages"`
}

// ContextMessageResponse is one visible chat message in the browser projection.
type ContextMessageResponse struct {
	ID              string  `json:"id"`
	Role            string  `json:"role"`
	Text            string  `json:"text"`
	Outcome         string  `json:"outcome"`
	Failure         *string `json:"failure"`
	CreatedAt       string  `json:"created_at"`
	SpeechAvailable bool    `json:"speech_available"`
}

// SplitTutorResponse separates the visible answer from its speech transcript.
func SplitTutorResponse(raw string) (visible string, transcript string, valid bool) {
	marker := "\n[tts_transcript]\n"
	if strings.Count(raw, marker) != 1 {
		return raw, "", false
	}
	parts := strings.SplitN(raw, marker, 2)
	visible, transcript = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	if visible == "" || transcript == "" {
		return raw, "", false
	}
	return visible, transcript, true
}

// Validate checks every message shape and length bound: user/assistant content
// up to 20000 chars, assistant tool_calls non-empty with non-empty call_id and
// name and arguments up to 8000 chars, and tool content up to 20000 chars with
// non-empty tool_call_id and name.
func Validate(ctx ProjectContext) error {
	for _, msg := range ctx.Messages {
		switch msg.Role {
		case "user", "assistant":
			if msg.Content != nil && utf8.RuneCountInString(*msg.Content) > maxTextChars {
				return errors.New("invalid")
			}
			if msg.Role == "assistant" && msg.ToolCalls != nil {
				if len(msg.ToolCalls) == 0 {
					return errors.New("invalid")
				}
				for _, call := range msg.ToolCalls {
					if call.CallID == "" || call.Name == "" || utf8.RuneCountInString(call.Arguments) > maxArgumentsChars {
						return errors.New("invalid")
					}
				}
			}
		case "tool":
			if msg.Content == nil || utf8.RuneCountInString(*msg.Content) > maxTextChars || msg.ToolCallID == "" || msg.Name == "" {
				return errors.New("invalid")
			}
		}
	}
	return nil
}

// validateWithoutToolRounds checks content and tool message bounds without
// inspecting assistant tool_calls; it is used when appending a tool result.
func validateWithoutToolRounds(ctx ProjectContext) error {
	for _, msg := range ctx.Messages {
		switch msg.Role {
		case "user", "assistant":
			if msg.Content != nil && utf8.RuneCountInString(*msg.Content) > maxTextChars {
				return errors.New("invalid")
			}
		case "tool":
			if msg.Content == nil || utf8.RuneCountInString(*msg.Content) > maxTextChars || msg.ToolCallID == "" || msg.Name == "" {
				return errors.New("invalid")
			}
		}
	}
	return nil
}

// Sanitize removes invalid tool results and incomplete tool-call rounds. A
// tool round is retained only when every expected call has exactly one later
// matching result; otherwise the output is truncated back to the round start.
func Sanitize(ctx ProjectContext) ProjectContext {
	sanitized := make([]ContextMessage, 0, len(ctx.Messages))
	index := 0
	for index < len(ctx.Messages) {
		msg := ctx.Messages[index]
		switch msg.Role {
		case "user":
			sanitized = append(sanitized, msg)
		case "tool":
			// Stray tool results without a retained round are dropped.
		case "assistant":
			if len(msg.ToolCalls) == 0 {
				sanitized = append(sanitized, msg)
				break
			}
			start := index
			expected := make([]string, 0, len(msg.ToolCalls))
			for _, call := range msg.ToolCalls {
				expected = append(expected, call.CallID)
			}
			found := make([]string, 0, len(expected))
			round := []ContextMessage{msg}
			cursor := index + 1
			for cursor < len(ctx.Messages) {
				next := ctx.Messages[cursor]
				if next.Role == "tool" {
					if containsString(expected, next.ToolCallID) && !containsString(found, next.ToolCallID) {
						found = append(found, next.ToolCallID)
						round = append(round, next)
					}
					cursor++
				} else if len(found) == len(expected) {
					break
				} else {
					truncate := start
					if truncate > len(sanitized) {
						truncate = len(sanitized)
					}
					return ProjectContext{Messages: sanitized[:truncate]}
				}
			}
			if len(found) != len(expected) {
				return ProjectContext{Messages: sanitized}
			}
			sanitized = append(sanitized, round...)
			index = cursor
			continue
		default:
			// Unknown roles are dropped.
		}
		index++
	}
	return ProjectContext{Messages: sanitized}
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// parse decodes a serialized context, rejecting unknown fields and trailing
// data.
func parse(serialized string) (ProjectContext, error) {
	var ctx ProjectContext
	decoder := json.NewDecoder(strings.NewReader(serialized))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&ctx); err != nil {
		return ProjectContext{}, errors.New("invalid")
	}
	if decoder.More() {
		return ProjectContext{}, errors.New("invalid")
	}
	return ctx, nil
}

// queryRower abstracts *sql.DB and *sql.Tx for owner-scoped context loads.
type queryRower interface {
	QueryRow(query string, args ...any) *sql.Row
	Exec(query string, args ...any) (sql.Result, error)
}

// execer abstracts *sql.DB and *sql.Tx for context saves.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// Create inserts an empty context row for projectID in the caller's
// transaction.
func Create(tx *sql.Tx, projectID int64) error {
	_, err := tx.Exec("INSERT INTO project_contexts (project_id, context_json) VALUES (?, ?)", projectID, `{"messages":[]}`)
	return err
}

// LoadForProject loads the context for projectID without an owner check,
// sanitizing it and persisting the sanitized form when it differs.
func LoadForProject(db *sql.DB, projectID int64) (ProjectContext, error) {
	var serialized string
	err := db.QueryRow("SELECT context_json FROM project_contexts WHERE project_id = ?", projectID).Scan(&serialized)
	if errors.Is(err, sql.ErrNoRows) {
		return ProjectContext{}, errors.New("not_found")
	}
	if err != nil {
		return ProjectContext{}, err
	}
	ctx, err := parse(serialized)
	if err != nil {
		return ProjectContext{}, err
	}
	sanitized := Sanitize(ctx)
	backfillIDs(&sanitized)
	reSerialized, err := json.Marshal(sanitized)
	if err != nil {
		return ProjectContext{}, err
	}
	if string(reSerialized) != serialized {
		if err := save(db, projectID, sanitized); err != nil {
			return ProjectContext{}, err
		}
	}
	return sanitized, nil
}

func backfillIDs(ctx *ProjectContext) {
	for i := range ctx.Messages {
		msg := &ctx.Messages[i]
		if msg.ID == "" && (msg.Role == "user" || (msg.Role == "assistant" && len(msg.ToolCalls) == 0)) && msg.Content != nil {
			msg.ID = uuid.New().String()
		}
	}
}

// LoadOwnerScoped loads the context for a project owned by userID, returning
// a not_found error when the project or its context row is missing.
func LoadOwnerScoped(db *sql.DB, userID, projectID int64) (ProjectContext, error) {
	return loadOwnerScoped(db, userID, projectID)
}

func loadOwnerScoped(q queryRower, userID, projectID int64) (ProjectContext, error) {
	serialized, err := loadRawSerialized(q, userID, projectID)
	if err != nil {
		return ProjectContext{}, err
	}
	ctx, err := parse(serialized)
	if err != nil {
		return ProjectContext{}, err
	}
	sanitized := Sanitize(ctx)
	backfillIDs(&sanitized)
	serializedSanitized, err := json.Marshal(sanitized)
	if err != nil {
		return ProjectContext{}, err
	}
	if string(serializedSanitized) != serialized {
		if _, err := q.Exec("UPDATE project_contexts SET context_json = ?, updated_at = CURRENT_TIMESTAMP WHERE project_id = ?", string(serializedSanitized), projectID); err != nil {
			return ProjectContext{}, err
		}
	}
	return sanitized, nil
}

func loadRawSerialized(q queryRower, userID, projectID int64) (string, error) {
	var serialized string
	err := q.QueryRow(
		"SELECT project_contexts.context_json FROM project_contexts JOIN projects ON projects.id = project_contexts.project_id WHERE project_contexts.project_id = ? AND projects.user_id = ?",
		projectID, userID,
	).Scan(&serialized)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("not_found")
	}
	if err != nil {
		return "", err
	}
	return serialized, nil
}

// Save persists ctx for projectID.
func Save(db *sql.DB, projectID int64, ctx ProjectContext) error {
	return save(db, projectID, ctx)
}

func save(e execer, projectID int64, ctx ProjectContext) error {
	serialized, err := json.Marshal(ctx)
	if err != nil {
		return err
	}
	_, err = e.Exec(
		"UPDATE project_contexts SET context_json = ?, updated_at = CURRENT_TIMESTAMP WHERE project_id = ?",
		string(serialized), projectID,
	)
	return err
}

// AppendUser loads the owner-scoped context and appends one user message in a
// transaction.
func AppendUser(db *sql.DB, userID, projectID int64, text, messageID string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ctx, err := loadOwnerScoped(tx, userID, projectID)
	if err != nil {
		return err
	}
	ctx.Messages = append(ctx.Messages, ContextMessage{ID: messageID, Role: "user", Content: &text})
	if err := save(tx, projectID, ctx); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveAssistant loads the owner-scoped context and appends one assistant
// message in a transaction; empty text and empty tool_calls are omitted.
func SaveAssistant(db *sql.DB, userID, projectID int64, text, messageID string, calls []ContextToolCall) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ctx, err := loadOwnerScoped(tx, userID, projectID)
	if err != nil {
		return err
	}
	msg := ContextMessage{ID: messageID, Role: "assistant"}
	if text != "" {
		msg.Content = &text
	}
	if len(calls) > 0 {
		msg.ToolCalls = calls
	}
	ctx.Messages = append(ctx.Messages, msg)
	if err := save(tx, projectID, ctx); err != nil {
		return err
	}
	return tx.Commit()
}

// AppendTool appends one tool result for the trailing assistant tool call in a
// transaction, validating the raw context without tool rounds first.
func AppendTool(db *sql.DB, userID, projectID int64, callID, name, content string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	serialized, err := loadRawSerialized(tx, userID, projectID)
	if err != nil {
		return err
	}
	ctx, err := parse(serialized)
	if err != nil {
		return err
	}
	if err := validateWithoutToolRounds(ctx); err != nil {
		return err
	}
	if len(ctx.Messages) == 0 {
		return errors.New("invalid")
	}
	last := ctx.Messages[len(ctx.Messages)-1]
	if last.Role != "assistant" || len(last.ToolCalls) == 0 {
		return errors.New("invalid")
	}
	matched := false
	for _, call := range last.ToolCalls {
		if call.CallID == callID && call.Name == name {
			matched = true
			break
		}
	}
	if !matched {
		return errors.New("invalid")
	}
	for _, msg := range ctx.Messages {
		if msg.Role == "tool" && msg.ToolCallID == callID {
			return errors.New("invalid")
		}
	}
	ctx.Messages = append(ctx.Messages, ContextMessage{Role: "tool", Content: &content, ToolCallID: callID, Name: name})
	if err := save(tx, projectID, ctx); err != nil {
		return err
	}
	return tx.Commit()
}

// Response derives the browser projection of the project context: only user
// and assistant messages with content, each with a fresh id, completed
// outcome, and one shared created_at timestamp.
func Response(db *sql.DB, projectID int64) (ProjectContextResponse, error) {
	ctx, err := LoadForProject(db, projectID)
	if err != nil {
		return ProjectContextResponse{}, err
	}
	createdAt := time.Now().UTC().Format(time.RFC3339)
	messages := make([]ContextMessageResponse, 0, len(ctx.Messages))
	for _, msg := range ctx.Messages {
		if msg.Content == nil {
			continue
		}
		if msg.Role != "user" && msg.Role != "assistant" {
			continue
		}
		text := *msg.Content
		speechAvailable := false
		if msg.Role == "assistant" {
			text, _, speechAvailable = SplitTutorResponse(text)
		}
		messages = append(messages, ContextMessageResponse{
			ID:              msg.ID,
			Role:            msg.Role,
			Text:            text,
			Outcome:         "completed",
			Failure:         nil,
			CreatedAt:       createdAt,
			SpeechAvailable: speechAvailable,
		})
	}
	return ProjectContextResponse{Version: 1, Messages: messages}, nil
}
