package server

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/help"
)

// withoutConsent are the tools that never touch the mailbox, so they answer
// even when the owner hasn't agreed. Every other tool, new ones included,
// needs the owner's yes.
var withoutConsent = map[string]bool{"about": true, "proton_mail_mcp_update": true}

// noAccess is the context key under which the tools that answer anyway find
// why there is no access, so they leave out what is the owner's.
type noAccess struct{}

// RequireConsent refuses every tool call that could touch the mailbox while
// check fails. check runs on each call, so withdrawing takes effect at once,
// also in a Claude that is already running (issue #234).
func RequireConsent(check func() error) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if !ok {
				return next(ctx, method, req)
			}
			if err := check(); err != nil {
				if withoutConsent[call.Params.Name] {
					return next(context.WithValue(ctx, noAccess{}, err), method, req)
				}
				text := err.Error()
				if errors.Is(err, config.ErrNoConsent) {
					text += "\nHelp: " + help.URL(help.NoConsent)
				}
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
			}
			return next(ctx, method, req)
		}
	}
}
