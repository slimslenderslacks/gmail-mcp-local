package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	gmailapi "google.golang.org/api/gmail/v1"
)

// registerTools attaches every tool the upstream
// gmailmcp.googleapis.com/mcp/v1 surface advertises (12 tools as of
// 2026-05). All Gmail API calls are made as the user "me" against the
// bearer token from the request.
func registerTools(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_threads",
		Description: "Search threads using a Gmail `q=` style query (e.g. `category:promotions`, `from:foo`, `is:unread`).",
	}, searchThreads)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_thread",
		Description: "Get the messages of a thread by its Gmail thread ID.",
	}, getThread)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_drafts",
		Description: "List drafts in the authenticated user's mailbox.",
	}, listDrafts)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_labels",
		Description: "List all labels (system + user) in the authenticated user's mailbox.",
	}, listLabels)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_draft",
		Description: "Create a draft email. Provide recipient lists, subject, and a text body.",
	}, createDraft)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_label",
		Description: "Create a new user-defined label.",
	}, createLabel)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_label",
		Description: "Update a user-defined label by ID.",
	}, updateLabel)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_label",
		Description: "Delete a user-defined label by ID.",
	}, deleteLabel)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "label_message",
		Description: "Add labels to a message by ID.",
	}, labelMessage)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "label_thread",
		Description: "Add labels to all messages in a thread.",
	}, labelThread)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "unlabel_message",
		Description: "Remove labels from a message by ID.",
	}, unlabelMessage)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "unlabel_thread",
		Description: "Remove labels from all messages in a thread.",
	}, unlabelThread)
}

type searchThreadsIn struct {
	Query        string `json:"query,omitempty" jsonschema:"A Gmail q-style query string. If omitted, all threads are listed."`
	PageSize     int64  `json:"pageSize,omitempty" jsonschema:"Maximum threads to return (Gmail caps at 500)."`
	PageToken    string `json:"pageToken,omitempty" jsonschema:"Continuation token from a previous page."`
	IncludeTrash bool   `json:"includeTrash,omitempty" jsonschema:"Include threads from SPAM/TRASH. Defaults to false."`
}

func searchThreads(ctx context.Context, _ *mcp.CallToolRequest, in searchThreadsIn) (*mcp.CallToolResult, any, error) {
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	call := svc.Users.Threads.List("me").Context(ctx)
	if in.Query != "" {
		call = call.Q(in.Query)
	}
	if in.PageSize > 0 {
		call = call.MaxResults(in.PageSize)
	}
	if in.PageToken != "" {
		call = call.PageToken(in.PageToken)
	}
	if in.IncludeTrash {
		call = call.IncludeSpamTrash(true)
	}
	resp, err := call.Do()
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(resp)
}

type getThreadIn struct {
	ThreadID string `json:"thread_id" jsonschema:"required,The Gmail thread ID to fetch."`
	Format   string `json:"format,omitempty" jsonschema:"One of: minimal, full, metadata. Defaults to full."`
}

func getThread(ctx context.Context, _ *mcp.CallToolRequest, in getThreadIn) (*mcp.CallToolResult, any, error) {
	if in.ThreadID == "" {
		return errResult(fmt.Errorf("thread_id is required")), nil, nil
	}
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	call := svc.Users.Threads.Get("me", in.ThreadID).Context(ctx)
	if in.Format != "" {
		call = call.Format(in.Format)
	}
	resp, err := call.Do()
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(resp)
}

type listDraftsIn struct {
	PageSize         int64  `json:"pageSize,omitempty"`
	PageToken        string `json:"pageToken,omitempty"`
	IncludeSpamTrash bool   `json:"includeSpamTrash,omitempty"`
	Query            string `json:"query,omitempty" jsonschema:"Optional Gmail q-style filter."`
}

func listDrafts(ctx context.Context, _ *mcp.CallToolRequest, in listDraftsIn) (*mcp.CallToolResult, any, error) {
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	call := svc.Users.Drafts.List("me").Context(ctx)
	if in.PageSize > 0 {
		call = call.MaxResults(in.PageSize)
	}
	if in.PageToken != "" {
		call = call.PageToken(in.PageToken)
	}
	if in.IncludeSpamTrash {
		call = call.IncludeSpamTrash(true)
	}
	if in.Query != "" {
		call = call.Q(in.Query)
	}
	resp, err := call.Do()
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(resp)
}

func listLabels(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	resp, err := svc.Users.Labels.List("me").Context(ctx).Do()
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(resp)
}

type createDraftIn struct {
	To      []string `json:"to,omitempty"`
	Cc      []string `json:"cc,omitempty"`
	Bcc     []string `json:"bcc,omitempty"`
	Subject string   `json:"subject,omitempty"`
	Body    string   `json:"body,omitempty" jsonschema:"Plain-text body. HTML is not supported by this tool."`
}

func createDraft(ctx context.Context, _ *mcp.CallToolRequest, in createDraftIn) (*mcp.CallToolResult, any, error) {
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	raw, err := buildRFC822(in)
	if err != nil {
		return errResult(err), nil, nil
	}
	draft := &gmailapi.Draft{Message: &gmailapi.Message{Raw: raw}}
	resp, err := svc.Users.Drafts.Create("me", draft).Context(ctx).Do()
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(resp)
}

func buildRFC822(in createDraftIn) (string, error) {
	var b strings.Builder
	writeAddr := func(name string, addrs []string) {
		if len(addrs) == 0 {
			return
		}
		fmt.Fprintf(&b, "%s: %s\r\n", name, strings.Join(addrs, ", "))
	}
	writeAddr("To", in.To)
	writeAddr("Cc", in.Cc)
	writeAddr("Bcc", in.Bcc)
	if in.Subject != "" {
		fmt.Fprintf(&b, "Subject: %s\r\n", in.Subject)
	}
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("\r\n")
	b.WriteString(in.Body)
	return base64.URLEncoding.EncodeToString([]byte(b.String())), nil
}

type createLabelIn struct {
	Name                  string `json:"name" jsonschema:"required,Display name of the label (case-sensitive)."`
	MessageListVisibility string `json:"messageListVisibility,omitempty" jsonschema:"show | hide"`
	LabelListVisibility   string `json:"labelListVisibility,omitempty" jsonschema:"labelShow | labelShowIfUnread | labelHide"`
}

func createLabel(ctx context.Context, _ *mcp.CallToolRequest, in createLabelIn) (*mcp.CallToolResult, any, error) {
	if in.Name == "" {
		return errResult(fmt.Errorf("name is required")), nil, nil
	}
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	resp, err := svc.Users.Labels.Create("me", &gmailapi.Label{
		Name:                  in.Name,
		MessageListVisibility: in.MessageListVisibility,
		LabelListVisibility:   in.LabelListVisibility,
	}).Context(ctx).Do()
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(resp)
}

type updateLabelIn struct {
	ID                    string `json:"id" jsonschema:"required,Label ID to update."`
	Name                  string `json:"name,omitempty"`
	MessageListVisibility string `json:"messageListVisibility,omitempty"`
	LabelListVisibility   string `json:"labelListVisibility,omitempty"`
}

func updateLabel(ctx context.Context, _ *mcp.CallToolRequest, in updateLabelIn) (*mcp.CallToolResult, any, error) {
	if in.ID == "" {
		return errResult(fmt.Errorf("id is required")), nil, nil
	}
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	patch := &gmailapi.Label{
		Id:                    in.ID,
		Name:                  in.Name,
		MessageListVisibility: in.MessageListVisibility,
		LabelListVisibility:   in.LabelListVisibility,
	}
	resp, err := svc.Users.Labels.Patch("me", in.ID, patch).Context(ctx).Do()
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(resp)
}

type deleteLabelIn struct {
	ID string `json:"id" jsonschema:"required"`
}

func deleteLabel(ctx context.Context, _ *mcp.CallToolRequest, in deleteLabelIn) (*mcp.CallToolResult, any, error) {
	if in.ID == "" {
		return errResult(fmt.Errorf("id is required")), nil, nil
	}
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	if err := svc.Users.Labels.Delete("me", in.ID).Context(ctx).Do(); err != nil {
		return errResult(err), nil, nil
	}
	return okJSON(`{"deleted":true}`), nil, nil
}

type labelMessageIn struct {
	MessageID string   `json:"message_id" jsonschema:"required"`
	LabelIDs  []string `json:"label_ids" jsonschema:"required"`
}

func labelMessage(ctx context.Context, _ *mcp.CallToolRequest, in labelMessageIn) (*mcp.CallToolResult, any, error) {
	return modifyMessage(ctx, in.MessageID, in.LabelIDs, nil)
}

func unlabelMessage(ctx context.Context, _ *mcp.CallToolRequest, in labelMessageIn) (*mcp.CallToolResult, any, error) {
	return modifyMessage(ctx, in.MessageID, nil, in.LabelIDs)
}

func modifyMessage(ctx context.Context, id string, add, remove []string) (*mcp.CallToolResult, any, error) {
	if id == "" {
		return errResult(fmt.Errorf("message_id is required")), nil, nil
	}
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	resp, err := svc.Users.Messages.Modify("me", id, &gmailapi.ModifyMessageRequest{
		AddLabelIds:    add,
		RemoveLabelIds: remove,
	}).Context(ctx).Do()
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(resp)
}

type labelThreadIn struct {
	ThreadID string   `json:"thread_id" jsonschema:"required"`
	LabelIDs []string `json:"label_ids" jsonschema:"required"`
}

func labelThread(ctx context.Context, _ *mcp.CallToolRequest, in labelThreadIn) (*mcp.CallToolResult, any, error) {
	return modifyThread(ctx, in.ThreadID, in.LabelIDs, nil)
}

func unlabelThread(ctx context.Context, _ *mcp.CallToolRequest, in labelThreadIn) (*mcp.CallToolResult, any, error) {
	return modifyThread(ctx, in.ThreadID, nil, in.LabelIDs)
}

func modifyThread(ctx context.Context, id string, add, remove []string) (*mcp.CallToolResult, any, error) {
	if id == "" {
		return errResult(fmt.Errorf("thread_id is required")), nil, nil
	}
	svc, err := gmailFromContext(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	resp, err := svc.Users.Threads.Modify("me", id, &gmailapi.ModifyThreadRequest{
		AddLabelIds:    add,
		RemoveLabelIds: remove,
	}).Context(ctx).Do()
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(resp)
}

func jsonResult(v any) (*mcp.CallToolResult, any, error) {
	out, err := json.Marshal(v)
	if err != nil {
		return errResult(err), nil, nil
	}
	return okJSON(string(out)), nil, nil
}
