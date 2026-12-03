package handler

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/multica-ai/multica/server/internal/testutil"
)

func TestListInboxSynthesizesQuickCreatePendingRows(t *testing.T) {
	workspaceID := dbfx.Workspace(t, "Pending quick create", "inbox-pending-"+uuid.NewString())
	dbfx.Member(t, workspaceID, testUserID, "owner")
	runtimeID := dbfx.Runtime(t, "pending-runtime", testutil.Cols{"workspace_id": workspaceID})
	agentID := dbfx.Agent(t, "pending-agent", runtimeID, testutil.Cols{"workspace_id": workspaceID})
	taskID := dbfx.Task(t, agentID, testutil.Cols{
		"runtime_id": runtimeID,
		"status":     "waiting_local_directory",
		"context": testutil.Raw(fmt.Sprintf(
			`'{"type":"quick_create","prompt":%q,"requester_id":%q,"workspace_id":%q}'::jsonb`,
			"帮我实现游戏\n第二行", testUserID, workspaceID)),
	})

	var items []InboxItemResponse
	testutil.Call(t, inboxWorkspaceHandler(testHandler.ListInbox),
		inboxRequest(http.MethodGet, "/api/inbox", workspaceID)).
		Want(http.StatusOK).
		JSON(&items)
	if len(items) != 0 {
		t.Fatalf("plain list returned %d rows, want 0 without the opt-in: %+v", len(items), items)
	}

	testutil.Call(t, inboxWorkspaceHandler(testHandler.ListInbox),
		inboxRequest(http.MethodGet, "/api/inbox?include_pending_quick_create=1", workspaceID)).
		Want(http.StatusOK).
		JSON(&items)

	if len(items) != 1 {
		t.Fatalf("items = %d, want 1: %+v", len(items), items)
	}
	got := items[0]
	if got.ID != taskID || got.Type != "quick_create_pending" {
		t.Fatalf("row = %+v, want pending task %s", got, taskID)
	}
	if !got.Read || got.Archived || got.IssueID != nil {
		t.Fatalf("pending row flags = read:%v archived:%v issue:%v", got.Read, got.Archived, got.IssueID)
	}
	if got.Title != "帮我实现游戏" {
		t.Errorf("title = %q, want the first prompt line", got.Title)
	}
	if got.ActorType == nil || *got.ActorType != "agent" || got.ActorID == nil || *got.ActorID != agentID {
		t.Errorf("actor = %v/%v, want agent/%s", got.ActorType, got.ActorID, agentID)
	}
	if got.IssueLabelIDs == nil {
		t.Error("issue_label_ids = nil, want an empty list")
	}

	otherUserID := dbfx.User(t, "Other Requester", "pending-other-"+uuid.NewString()+"@example.com")
	dbfx.Member(t, workspaceID, otherUserID, "member")
	dbfx.Task(t, agentID, testutil.Cols{
		"runtime_id": runtimeID,
		"status":     "queued",
		"context": testutil.Raw(fmt.Sprintf(
			`'{"type":"quick_create","prompt":%q,"requester_id":%q,"workspace_id":%q}'::jsonb`,
			"another user task", otherUserID, workspaceID)),
	})

	items = nil
	testutil.Call(t, inboxWorkspaceHandler(testHandler.ListInbox),
		inboxRequest(http.MethodGet, "/api/inbox?include_pending_quick_create=1", workspaceID)).
		Want(http.StatusOK).
		JSON(&items)
	if len(items) != 1 || items[0].ID != taskID {
		t.Fatalf("requester scoping: items = %+v, want only task %s", items, taskID)
	}

	dbfx.Exec(t, `UPDATE agent_task_queue SET status = 'completed' WHERE id = $1`, taskID)
	items = nil
	testutil.Call(t, inboxWorkspaceHandler(testHandler.ListInbox),
		inboxRequest(http.MethodGet, "/api/inbox?include_pending_quick_create=1", workspaceID)).
		Want(http.StatusOK).
		JSON(&items)
	if len(items) != 0 {
		t.Fatalf("terminal task still yielded %d placeholder rows", len(items))
	}
}
