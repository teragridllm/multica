package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

const quickCreatePendingTitleLimit = 200

// quickCreatePendingRows synthesizes the inbox's "creating" placeholder from
// quick-create tasks the requester still has in flight. A task's status is the
// source of truth: the row appears with the task and disappears when it
// finishes, when the existing done/failed notification takes over.
func (h *Handler) quickCreatePendingRows(ctx context.Context, workspaceID, requesterID pgtype.UUID) []InboxItemResponse {
	tasks, err := h.Queries.ListInFlightQuickCreateTasksForRequester(ctx, db.ListInFlightQuickCreateTasksForRequesterParams{
		WorkspaceID: workspaceID,
		RequesterID: util.UUIDToString(requesterID),
	})
	if err != nil {
		// Additive surface: a placeholder failure must not break the inbox.
		slog.Warn("quick-create pending rows: list failed", "error", err)
		return nil
	}

	out := make([]InboxItemResponse, 0, len(tasks))
	for _, task := range tasks {
		var qc service.QuickCreateContext
		if err := json.Unmarshal(task.Context, &qc); err != nil {
			continue
		}
		title := quickCreatePendingTitle(qc.Prompt)
		if title == "" {
			title = "Quick create"
		}
		details, _ := json.Marshal(map[string]string{
			"task_id":         util.UUIDToString(task.ID),
			"agent_id":        util.UUIDToString(task.AgentID),
			"original_prompt": qc.Prompt,
		})
		out = append(out, InboxItemResponse{
			ID:            util.UUIDToString(task.ID),
			WorkspaceID:   util.UUIDToString(workspaceID),
			RecipientType: "member",
			RecipientID:   util.UUIDToString(requesterID),
			Type:          "quick_create_pending",
			Severity:      "info",
			IssueID:       nil,
			Title:         title,
			Body:          nil,
			Read:          true,
			Archived:      false,
			CreatedAt:     util.TimestampToString(task.CreatedAt),
			ActorType:     strPtrOrNil("agent"),
			ActorID:       uuidToPtr(task.AgentID),
			Details:       details,
			IssueLabelIDs: []string{},
		})
	}
	return out
}

// quickCreatePendingTitle is the first non-empty prompt line, capped so one
// pasted document cannot make a list row enormous.
func quickCreatePendingTitle(prompt string) string {
	for _, line := range strings.Split(prompt, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > quickCreatePendingTitleLimit {
			runes := []rune(line)
			line = string(runes[:quickCreatePendingTitleLimit-1]) + "…"
		}
		return line
	}
	return ""
}

// sortInboxResponses keeps the merged list newest first. Timestamps are parsed
// rather than compared as strings so the order holds regardless of offset
// formatting.
func sortInboxResponses(items []InboxItemResponse) {
	sort.SliceStable(items, func(i, j int) bool {
		ti, tj := parseInboxTime(items[i].CreatedAt), parseInboxTime(items[j].CreatedAt)
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return items[i].ID > items[j].ID
	})
}

func parseInboxTime(value string) time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return t
}
