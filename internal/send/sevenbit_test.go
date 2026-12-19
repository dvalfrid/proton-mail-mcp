package send

import (
	"mime"
	"strings"
	"testing"

	"github.com/emersion/go-message/mail"
)

// attached is a draft whose attachment's name is written raw, 8-bit, in
// its part's headers, the way the message reached Proton in issue #221.
const attached = "From: owner@example.com\r\n" +
	"To: alice@example.com\r\n" +
	"Subject: =?utf-8?q?Offert_f=C3=B6r_webben?=\r\n" +
	"Content-Type: multipart/mixed; boundary=\"outer\"\r\n" +
	"\r\n" +
	"--outer\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"Content-Transfer-Encoding: quoted-printable\r\n" +
	"\r\n" +
	"Hej, h=C3=A4r =C3=A4r offerten.\r\n" +
	"--outer\r\n" +
	"Content-Type: application/pdf; name=\"åäö webbförvaltning.pdf\"\r\n" +
	"Content-Disposition: attachment;\r\n" +
	" filename=\"åäö webbförvaltning.pdf\"\r\n" +
	"Content-Description: Offert för webbförvaltning\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"JVBERi0xLjQK\r\n" +
	"--outer--\r\n"

// What is sent is 7-bit clean, so Proton takes it, and the attachment
// keeps its name (issue #221).
func TestPrepareMakesHeadersSevenBit(t *testing.T) {
	t.Parallel()
	m, err := Prepare([]byte(attached), []string{"alice@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(m.data)
	for i, line := range strings.Split(out, "\r\n") {
		for _, r := range line {
			if r > 127 {
				t.Fatalf("line %d is not 7-bit clean: %q\n%s", i+1, line, out)
			}
		}
	}

	// Read back as any client would: the name and the description are the
	// same, and the bodies are untouched.
	r, err := mail.CreateReader(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	var names, descs []string
	for {
		p, err := r.NextPart()
		if err != nil {
			break
		}
		if h, ok := p.Header.(*mail.AttachmentHeader); ok {
			name, err := h.Filename()
			if err != nil {
				t.Fatal(err)
			}
			_, params, _ := h.ContentType()
			desc, _ := new(mime.WordDecoder).DecodeHeader(h.Get("Content-Description"))
			names = append(names, name, params["name"])
			descs = append(descs, desc)
		}
	}
	if len(names) != 2 || names[0] != "åäö webbförvaltning.pdf" || names[1] != "åäö webbförvaltning.pdf" {
		t.Errorf("names read back: %q", names)
	}
	if len(descs) != 1 || descs[0] != "Offert för webbförvaltning" {
		t.Errorf("description read back: %q", descs)
	}
	for _, body := range []string{"Hej, h=C3=A4r =C3=A4r offerten.\r\n", "JVBERi0xLjQK\r\n"} {
		if !strings.Contains(out, body) {
			t.Errorf("a body changed: %q is missing\n%s", body, out)
		}
	}
}

// A message that is already 7-bit clean is sent byte for byte as it was,
// apart from Bridge's internal headers.
func TestPrepareKeepsCleanMessages(t *testing.T) {
	t.Parallel()
	clean := strings.ReplaceAll(strings.ReplaceAll(attached, "åäö webbförvaltning.pdf", "offer.pdf"), "Offert för webbförvaltning", "Offer")
	m, err := Prepare([]byte(clean), []string{"alice@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if string(m.data) != clean {
		t.Errorf("changed:\n%s\nwant:\n%s", m.data, clean)
	}
}
