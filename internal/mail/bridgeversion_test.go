package mail

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2/imapclient"
)

// bridgeAnswering is a connection to a server that greets like Bridge,
// answers ID with answer, and every command with OK. The in-memory server
// can't answer ID.
func bridgeAnswering(t *testing.T, answer string) *imapclient.Client {
	t.Helper()
	client, server := net.Pipe()
	go func() {
		_, _ = io.WriteString(server, "* OK [CAPABILITY AUTH=PLAIN ID IDLE IMAP4rev1 MOVE UIDPLUS UNSELECT] Proton Mail Bridge 03.27.03\r\n") // test connection
		for lines := bufio.NewScanner(server); lines.Scan(); {
			tag, command, _ := strings.Cut(lines.Text(), " ")
			if strings.HasPrefix(command, "ID ") {
				_, _ = io.WriteString(server, answer+"\r\n") // test connection
			}
			_, _ = fmt.Fprintf(server, "%s OK done\r\n", tag) // test connection
		}
	}()
	ic := imapclient.New(client, nil)
	t.Cleanup(func() { _ = ic.Close(); _ = server.Close() })
	return ic
}

// The version is read from the answer a real Bridge gives, by the real IMAP
// library, and the connection still works after it (issue #238).
func TestAskBridgeVersion(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		answer string
		want   bridgeRelease
		err    error
	}{
		"Bridge 3.27.3": {`* ID ("name" "Proton Mail Bridge" "version" "03.27.03" "os" "windows" "vendor" "TODO" "support-url" "TODO")`, bridgeRelease{3, 27, 3}, nil},
		"no answer":     {"* ID NIL", bridgeRelease{}, errVersionUnknown},
		"not Bridge":    {`* ID ("name" "Dovecot" "version" "03.27.03")`, bridgeRelease{}, errVersionUnknown},
	} {
		ic := bridgeAnswering(t, tc.answer)
		if got, err := askBridgeVersion(ic); got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%s: askBridgeVersion = %v, %v; want %v, %v", name, got, err, tc.want, tc.err)
		}
		if err := ic.Noop().Wait(); err != nil {
			t.Errorf("%s: the connection is broken after ID: %v", name, err)
		}
	}
}

// If the version can't be read, nothing is changed, and the error says so
// instead of that the change may be partly done.
func TestUnreadableBridgeVersionChangesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c, srv, _ := newClient(t)
	old := oldDraft(t, c, srv)
	unreadable := errors.New("unreadable")
	c.bridgeVersion = func(*imapclient.Client) (bridgeRelease, error) { return bridgeRelease{}, unreadable }

	_, updateErr := c.UpdateDraft(ctx, old.UIDs[0], old.UIDValidity, newVersion)
	_, trashErr := c.Trash(ctx, old)
	for name, err := range map[string]error{"UpdateDraft": updateErr, "Trash": trashErr} {
		if !errors.Is(err, unreadable) || errors.Is(err, ErrChangeFailed) || !strings.Contains(err.Error(), "nothing was changed") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if srv.Sent("APPEND") || srv.Sent("MOVE") || count(t, c, "Drafts") != 1 {
		t.Error("something was changed")
	}
}
