// Command proton-mail-mcp is an MCP server (stdio) that exposes a Proton Mail
// inbox to Claude via Proton Mail Bridge on localhost.
//
// Settings come from, in order of precedence: the environment; a .env file
// (the one named by PROTON_MCP_ENV_FILE, else .env next to the executable);
// and the settings that proton-mail-mcp setup wrote to the user's config
// directory, with the password in the OS credential store.
//
// Commands: (none) runs the MCP server on stdio; setup sets it up
// interactively; check diagnoses the connection to Bridge.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dvalfrid/proton-mail-mcp/internal/check"
	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/fetch"
	"github.com/dvalfrid/proton-mail-mcp/internal/help"
	"github.com/dvalfrid/proton-mail-mcp/internal/keystore"
	"github.com/dvalfrid/proton-mail-mcp/internal/mail"
	"github.com/dvalfrid/proton-mail-mcp/internal/send"
	"github.com/dvalfrid/proton-mail-mcp/internal/server"
	"github.com/dvalfrid/proton-mail-mcp/internal/setup"
	"github.com/dvalfrid/proton-mail-mcp/internal/update"
)

// version is set at build time: -ldflags "-X main.version=...".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		_, _ = fmt.Fprintln(os.Stderr, "proton-mail-mcp", version) // stdout is reserved for MCP
		return
	}

	// stdout carries the MCP protocol; all logging goes to stderr.
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	switch flag.Arg(0) {
	case "":
	case "check":
		os.Exit(runCheck())
	case "setup":
		os.Exit(runSetup(flag.Args()[1:]))
	case "settings":
		os.Exit(runSettings(flag.Args()[1:]))
	default:
		logger.Error("unknown command", "command", flag.Arg(0), "usage", "proton-mail-mcp [-version] [setup | check | settings [set <option> <value>]]")
		os.Exit(2)
	}

	if err := run(logger); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// loadConfig reads the settings as check.Load does, for the server next to
// this program. The second result names where settings were looked for.
func loadConfig() (config.Config, string, error) {
	exe, err := os.Executable()
	if err != nil {
		return config.Config{}, "", fmt.Errorf("locate executable: %w", err)
	}
	dir, err := config.Dir()
	if err != nil {
		return config.Config{}, check.EnvFile(exe), err
	}
	return check.Load(check.EnvFile(exe), dir, keystore.OS{}.Get)
}

// runSettings shows or changes the owner's options in the terminal
// (issue #180). Output goes to stderr: stdout is reserved for MCP.
func runSettings(args []string) int {
	dir, err := config.Dir()
	if err == nil {
		var exe string
		if exe, err = os.Executable(); err == nil {
			registered := exe // as setup registers it
			if p, err := filepath.EvalSymlinks(exe); err == nil {
				registered = p
			}
			err = setup.SettingsCommand{Dir: dir, EnvFile: check.EnvFile(exe), In: os.Stdin, Out: os.Stderr, Exe: registered, Clients: setup.DefaultClients()}.Run(args)
		}
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err) // nowhere else to report it
		return 1
	}
	return 0
}

// runSetup runs the interactive setup in the terminal and returns the exit
// code. Output goes to stderr: stdout is reserved for MCP, even here.
func runSetup(args []string) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	imapPort := fs.Int("imap-port", 0, "Bridge's IMAP port, if not 1143")
	smtpPort := fs.Int("smtp-port", 0, "Bridge's SMTP port, if not 1025")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir, err := config.Dir()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err) // nowhere else to report it
		return 1
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "locate this program:", err) // nowhere else to report it
		return 1
	}
	err = setup.Run(context.Background(), setup.Options{
		Out: os.Stderr, Prompt: &setup.Terminal{In: os.Stdin, Out: os.Stderr}, Store: keystore.OS{},
		Dir: dir, Exe: exe, IMAPPort: *imapPort, SMTPPort: *smtpPort, Clients: setup.DefaultClients(),
	})
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "setup did not finish:", err) // nowhere else to report it
		return 1
	}
	return runCheck()
}

// runCheck prints the diagnostics to stderr (stdout is reserved for MCP,
// even here) and returns the exit code.
func runCheck() int {
	cfg, envFile, err := loadConfig()
	exe, exeErr := os.Executable()
	if exeErr == nil {
		exe, exeErr = filepath.EvalSymlinks(exe)
	}
	if exeErr != nil {
		exe = "" // then any copy counts as this one
	}
	steps := check.Run(context.Background(), check.Input{Config: cfg, LoadErr: err, SettingsFile: envFile, Exe: exe})
	check.Print(os.Stderr, steps)
	if check.Failed(steps) {
		return 1
	}
	return 0
}

func run(logger *slog.Logger) error {
	mailClient, folders, images, sender, settings, updates := connect(logger)
	defer func() { _ = mailClient.Close() }() // best effort on shutdown

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	srv := server.New(version, mailClient, folders, images,
		updates, // only proton_mail_mcp_update uses it, and only when the owner asks (STANDARDS.md#update-check)
		sender, settings...)
	srv.AddReceivingMiddleware(server.RequireConsent(func() error {
		dir, err := config.Dir()
		if err != nil {
			return err
		}
		return config.CheckConsent(dir)
	}))
	err := srv.Run(ctx, &mcp.StdioTransport{})
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

// connect returns the mail client for the settings. Without usable
// settings it returns one whose every call says to run setup: the server
// still starts, so Claude can tell the owner in the chat, rather than the
// client only showing a disconnected server. No connection is made then.
// It also returns the attachment and outbox folders, empty without settings, and the
// image fetcher for fetch_image, nil unless PROTON_ALLOW_REMOTE_IMAGES=1, and
// the sender for send_draft, which refuses unless sending is switched on,
// and the update check for the owner's channel.
func connect(logger *slog.Logger) (*mail.Client, server.Folders, server.ImageFetcher, *send.Sender, []config.Option, update.Source) {
	cfg, _, err := loadConfig()
	if err == nil {
		var tlsCfg *tls.Config
		if tlsCfg, err = mail.TLSConfig(cfg.Host, cfg.CertFile); err == nil {
			// Only non-secret fields are logged; the Config itself is never
			// passed to the logger.
			logger.Info("starting", "version", version, "imap", cfg.IMAPAddr(), "allow_send", cfg.AllowSend, "allow_remote_images", cfg.AllowRemoteImages)
			// A clear warning in the client's log if Bridge isn't usable
			// right now. The server starts anyway: Bridge may start later.
			if err := check.Startup(context.Background(), cfg); err != nil {
				logger.Warn("Bridge not ready", "err", err, "help", help.URL(help.BridgeDown))
			}
			var images server.ImageFetcher
			if cfg.AllowRemoteImages {
				images = fetch.New(mail.MaxImageBytes)
			}
			return mail.New(mail.Options{
					Addr: cfg.IMAPAddr(), User: cfg.User, Password: cfg.Password,
					TLSConfig: tlsCfg, MaxChanges: cfg.MaxChanges, Logger: logger,
				}), server.Folders{Attachments: cfg.AttachmentDir, Outbox: cfg.OutboxDir, LabelColors: cfg.LabelColors}, images,
				send.New(send.Options{
					Allowed: cfg.AllowSend, Addr: cfg.SMTPAddr(), TLSConfig: tlsCfg, // Bridge uses one certificate for IMAP and SMTP
					User: cfg.User, Password: cfg.Password,
				}), cfg.Options, update.ForChannel(fetch.New(0), cfg.UpdateChannel)
		}
	}
	logger.Error("not set up; every tool will say so", "version", version, "err", err, "help", help.URL(help.NotSetUp))
	return mail.NewUnconfigured(err, logger), server.Folders{}, nil, nil, nil, fetch.New(0)
}
