// Package testutil starts in-memory mail servers for tests, so no test needs
// Proton or Bridge. The servers speak real IMAP (go-imap's imapserver with
// the imapmemserver backend) over STARTTLS, like Bridge does.
package testutil

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	netmail "net/mail"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// Test account. The password is deliberately distinctive so tests can assert
// it never leaks into output or logs.
const (
	User     = "alice@example.com"
	Password = "test-bridge-password-6f1c"
)

// Folders created in every test server, named like Proton Mail Bridge's.
var Folders = []string{"INBOX", "Drafts", "Sent", "Trash", "Spam", "Archive", "All Mail", "Starred", "Folders/Work", "Labels/Travel"}

// specialUse gives Bridge's system mailboxes their attributes, as Bridge
// does (docs/bridge.md §4).
var specialUse = map[string]imap.MailboxAttr{
	"Drafts": imap.MailboxAttrDrafts, "Sent": imap.MailboxAttrSent, "Trash": imap.MailboxAttrTrash,
	"Spam": imap.MailboxAttrJunk, "Archive": imap.MailboxAttrArchive, "All Mail": imap.MailboxAttrAll,
	"Starred": imap.MailboxAttrFlagged,
}

// IMAPServer is a running in-memory IMAP server.
type IMAPServer struct {
	Host string
	Port int

	user       *imapmemserver.User
	cert       *Cert
	transcript *syncBuffer
	refuse     *atomic.Pointer[string]   // set by RefuseChanges
	created    *atomic.Pointer[[]string] // by CreateMailbox, listed after Folders
}

// RefuseChanges makes the server answer every STORE, COPY and MOVE with NO
// and text, as Bridge does when it can't reach Proton ("failed request (API
// unreachable)", docs/bridge.md §10). Nothing is changed. "" stops it.
func (s *IMAPServer) RefuseChanges(text string) {
	if text == "" {
		s.refuse.Store(nil)
		return
	}
	s.refuse.Store(&text)
}

// NewIMAPServer starts a server on 127.0.0.1 with the test account and
// Folders. It is stopped when the test ends.
func NewIMAPServer(t testing.TB) *IMAPServer {
	t.Helper()
	return newIMAPServer(t, NewCert(t))
}

func newIMAPServer(t testing.TB, cert *Cert) *IMAPServer {
	t.Helper()

	mem := imapmemserver.New()
	user := imapmemserver.NewUser(User, Password)
	for _, name := range Folders {
		if err := user.Create(name, nil); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	mem.AddUser(user)

	transcript := &syncBuffer{}
	refuse := &atomic.Pointer[string]{}
	created := &atomic.Pointer[[]string]{}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return bridgeList{Session: mem.NewSession(), refuse: refuse, created: created}, nil, nil
		},
		TLSConfig:   &tls.Config{Certificates: []tls.Certificate{cert.TLS}, MinVersion: tls.VersionTLS12},
		Caps:        imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapMove: {}, imap.CapUIDPlus: {}},
		DebugWriter: transcript,
		Logger:      newTestLogger(t),
	})

	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = srv.Serve(ln) }() // returns when the server is closed
	t.Cleanup(func() { _ = srv.Close() })

	return &IMAPServer{
		Host:       "127.0.0.1",
		Port:       ln.Addr().(*net.TCPAddr).Port,
		user:       user,
		cert:       cert,
		transcript: transcript,
		refuse:     refuse,
		created:    created,
	}
}

// Addr returns host:port.
func (s *IMAPServer) Addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// CertFile writes the server's certificate to a temp file and returns its
// path, like a certificate exported from Bridge.
func (s *IMAPServer) CertFile(t testing.TB) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bridge.pem")
	if err := os.WriteFile(path, s.cert.PEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// AddMessage appends a raw RFC 5322 message to mailbox with the given flags.
// Line endings are normalised to CRLF.
func (s *IMAPServer) AddMessage(t testing.TB, mailbox, raw string, flags ...imap.Flag) {
	t.Helper()
	// The internal (received) date follows the Date header, as Bridge's does
	// for almost all synced mail; without one it is now.
	var internal time.Time
	if m, err := netmail.ReadMessage(strings.NewReader(raw)); err == nil {
		if d, err := m.Header.Date(); err == nil {
			internal = d
		}
	}
	s.AddMessageAt(t, mailbox, raw, internal, flags...)
}

// AddMessageAt is AddMessage with an explicit internal (received) date, for
// tests where it differs from the Date header. A zero time means now.
func (s *IMAPServer) AddMessageAt(t testing.TB, mailbox, raw string, internal time.Time, flags ...imap.Flag) {
	t.Helper()
	raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\n", "\r\n")
	opts := &imap.AppendOptions{Flags: flags, Time: internal}
	if _, err := s.user.Append(mailbox, literal{bytes.NewReader([]byte(raw))}, opts); err != nil {
		t.Fatalf("append to %s: %v", mailbox, err)
	}
}

// CreateMailbox adds a mailbox, such as another Labels/ one.
func (s *IMAPServer) CreateMailbox(t testing.TB, name string) {
	t.Helper()
	if err := s.user.Create(name, nil); err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	var names []string
	if old := s.created.Load(); old != nil {
		names = slices.Clone(*old)
	}
	names = append(names, name)
	s.created.Store(&names)
}

// Resync empties mailbox and gives it a new UIDVALIDITY, as Bridge does when
// it resyncs from scratch: the next messages added get UIDs from 1 again.
func (s *IMAPServer) Resync(t testing.TB, mailbox string) {
	t.Helper()
	if err := s.user.Delete(mailbox); err != nil {
		t.Fatalf("delete %s: %v", mailbox, err)
	}
	if err := s.user.Create(mailbox, nil); err != nil {
		t.Fatalf("create %s: %v", mailbox, err)
	}
}

// Unseen returns the number of messages without \Seen in mailbox, read
// directly from the backend.
func (s *IMAPServer) Unseen(t testing.TB, mailbox string) uint32 {
	t.Helper()
	st, err := s.user.Status(mailbox, &imap.StatusOptions{NumUnseen: true})
	if err != nil {
		t.Fatalf("status %s: %v", mailbox, err)
	}
	return *st.NumUnseen
}

// Transcript returns everything the server sent and received so far, for
// asserting which commands a client used.
func (s *IMAPServer) Transcript() string { return s.transcript.String() }

// Commands returns the commands the client sent, one per line ("T11 UID MOVE
// 1 \"Archive\""), without the server's responses: a server's "* 1 EXPUNGE"
// after a MOVE, or MOVE in its capabilities, is not something the client did.
func (s *IMAPServer) Commands() []string {
	var cmds []string
	for line := range strings.SplitSeq(s.Transcript(), "\n") {
		line = strings.TrimSpace(line)
		tag, rest, ok := strings.Cut(line, " ")
		if !ok || len(tag) < 2 || tag[0] != 'T' || strings.Trim(tag[1:], "0123456789") != "" {
			continue
		}
		if verb, _, _ := strings.Cut(rest, " "); verb == "OK" || verb == "NO" || verb == "BAD" {
			continue
		}
		cmds = append(cmds, line)
	}
	return cmds
}

// Sent reports whether any command the client sent contains substr.
func (s *IMAPServer) Sent(substr string) bool {
	return slices.ContainsFunc(s.Commands(), func(c string) bool { return strings.Contains(c, substr) })
}

type literal struct{ *bytes.Reader }

func (l literal) Size() int64 { return l.Reader.Size() }

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// testLogger sends the server's log to the test's log until the test cleans
// up. The server's connection goroutines can outlive srv.Close, and t.Logf
// after the test has finished is a data race (seen with -race in CI).
type testLogger struct {
	t      testing.TB
	mu     sync.Mutex
	closed bool
}

func newTestLogger(t testing.TB) *testLogger {
	l := &testLogger{t: t}
	t.Cleanup(func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.closed = true
	})
	return l
}

func (l *testLogger) Printf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		l.t.Logf("imapserver: "+format, args...)
	}
}

// bridgeList answers LIST as Bridge does: every folder with its special-use
// attribute, without SPECIAL-USE being advertised or asked for
// (docs/bridge.md §1, §4). imapmemserver can't store the attributes, so the
// folders are listed here from Folders, which tests don't add to.
type bridgeList struct {
	imapserver.Session
	refuse  *atomic.Pointer[string]
	created *atomic.Pointer[[]string]
}

// refused is the NO a refusing server answers a change with, or nil.
func (s bridgeList) refused() error {
	if text := s.refuse.Load(); text != nil {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: *text}
	}
	return nil
}

// Store refuses when RefuseChanges is set.
func (s bridgeList) Store(w *imapserver.FetchWriter, numSet imap.NumSet, flags *imap.StoreFlags, options *imap.StoreOptions) error {
	if err := s.refused(); err != nil {
		return err
	}
	return s.Session.Store(w, numSet, flags, options)
}

// Copy refuses when RefuseChanges is set.
func (s bridgeList) Copy(numSet imap.NumSet, dest string) (*imap.CopyData, error) {
	if err := s.refused(); err != nil {
		return nil, err
	}
	return s.Session.Copy(numSet, dest)
}

func (s bridgeList) List(w *imapserver.ListWriter, ref string, patterns []string, options *imap.ListOptions) error {
	if len(patterns) == 0 {
		return s.Session.List(w, ref, patterns, options)
	}
	names := slices.Clone(Folders)
	if created := s.created.Load(); created != nil {
		names = append(names, *created...)
	}
	slices.Sort(names)
	for _, name := range names {
		if !slices.ContainsFunc(patterns, func(p string) bool { return imapserver.MatchList(name, '/', ref, p) }) {
			continue
		}
		data := imap.ListData{Mailbox: name, Delim: '/'}
		if attr, ok := specialUse[name]; ok {
			data.Attrs = []imap.MailboxAttr{attr}
		}
		if err := w.WriteList(&data); err != nil {
			return err
		}
	}
	return nil
}

// Move passes MOVE through: the embedded interface hides the session's own
// Move, and the server advertises MOVE.
func (s bridgeList) Move(w *imapserver.MoveWriter, numSet imap.NumSet, dest string) error {
	if err := s.refused(); err != nil {
		return err
	}
	m, ok := s.Session.(imapserver.SessionMove)
	if !ok {
		return errors.New("session does not support MOVE")
	}
	return m.Move(w, numSet, dest)
}

// SilentServer accepts connections and never answers, like a hung Bridge.
// It returns its address. A client's timeout always fires against it,
// however fast the machine, unlike a timeout of a microsecond.
func SilentServer(t testing.TB) string {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return // closed at cleanup
			}
			t.Cleanup(func() { _ = conn.Close() })
		}
	}()
	return ln.Addr().String()
}
