package server

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/mail"
)

// Guardrail (issue #234): without the owner's consent every tool is refused
// before it runs, except the two that never touch the mailbox. It holds for
// tools added later too, and from the call after a withdrawal.
func TestRequireConsent(t *testing.T) {
	t.Parallel()
	var refused error
	m := mail.NewUnconfigured(config.ErrNoConsent, nil)
	s := New("test", m, Folders{}, nil, nil, nil, config.Option{Name: "label colors", Value: "Secret label=blue"})
	s.AddReceivingMiddleware(RequireConsent(func() error { return refused }))
	ran := 0
	mcp.AddTool(s, &mcp.Tool{Name: "added_later"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, struct{}, error) {
		ran++
		return nil, struct{}{}, nil
	})
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ss.Close() }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()

	if r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "added_later"}); err != nil || r.IsError || ran != 1 {
		t.Fatalf("with consent: %+v, %v, ran %d", r, err, ran)
	}

	refused = config.ErrNoConsent // withdrawn while the server runs
	tools, err := cs.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) < 10 {
		t.Fatalf("tools = %v, %v", tools, err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "about" || tool.Name == "proton_mail_mcp_update" {
			continue
		}
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool.Name})
		if err != nil || !r.IsError {
			t.Errorf("%s ran without consent: %+v, %v", tool.Name, r, err)
			continue
		}
		if text := r.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, config.ErrNoConsent.Error()) || !strings.Contains(text, "#claude-has-no-access") {
			t.Errorf("%s: %q", tool.Name, text)
		}
	}
	if ran != 1 {
		t.Errorf("the handler ran %d times", ran)
	}
	// about answers, but without the owner's settings or the login.
	about := func() string {
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "about"})
		if err != nil || r.IsError {
			t.Fatalf("about: %+v, %v", r, err)
		}
		return r.Content[0].(*mcp.TextContent).Text
	}
	if text := about(); strings.Contains(text, "Secret label") || !strings.Contains(text, "Not checked") {
		t.Errorf("about without consent: %s", text)
	}
	refused = nil
	if text := about(); !strings.Contains(text, "Secret label") || strings.Contains(text, "Not checked") {
		t.Errorf("about with consent: %s", text)
	}
}
