package send

import (
	"bytes"
	"mime"
	"net/mail"
	"strings"
)

// sevenBitHeaders makes every header field of msg 7-bit clean: the
// message's own header and each MIME part's. Proton refuses a message
// whose MIME is not 7-bit clean, and a draft can come back from Bridge with
// an attachment's name written raw, as UTF-8 (issue #221). Bodies are left
// as they are: Bridge sends them in base64 when they aren't 7-bit.
//
// A field with a non-ASCII byte is written again:
//   - Content-Type and Content-Disposition with their parameters encoded,
//     filename as RFC 2231 and name as an RFC 2047 encoded-word, which
//     older clients read;
//   - address fields with each display name encoded (RFC 2047);
//   - any other field as RFC 2047 encoded-words.
//
// A message with no non-ASCII byte is returned as it is.
func sevenBitHeaders(msg []byte) []byte {
	if isASCII(msg) {
		return msg
	}
	var (
		out        bytes.Buffer
		inHeader   = true // the message starts with its header
		block      [][]byte
		boundaries []string
	)
	endBlock := func() {
		for _, f := range block {
			out.Write(encodeField(f))
			if b := boundaryOf(f); b != "" {
				boundaries = append(boundaries, b)
			}
		}
		block = nil
	}
	for _, line := range splitLines(msg) {
		bare := bytes.TrimRight(line, "\r\n")
		if !inHeader {
			out.Write(line)
			if opensPart(bare, boundaries) {
				inHeader = true
			}
			continue
		}
		switch {
		case len(bare) == 0: // the blank line that ends the header
			endBlock()
			out.Write(line)
			inHeader = false
		case (line[0] == ' ' || line[0] == '\t') && len(block) > 0: // a folded line
			block[len(block)-1] = append(block[len(block)-1], line...)
		default:
			block = append(block, append([]byte(nil), line...))
		}
	}
	endBlock() // a header with no body after it
	return out.Bytes()
}

// encodeField writes one header field (with its folded lines) again if it
// has a non-ASCII byte, else returns it as it is.
func encodeField(f []byte) []byte {
	if isASCII(f) {
		return f
	}
	eol := "\n"
	if bytes.HasSuffix(f, []byte("\r\n")) {
		eol = "\r\n"
	}
	key, value, ok := strings.Cut(string(f), ":")
	if !ok {
		return f // not a field: leave it to Proton to judge
	}
	value = unfold(value)
	var v string
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "content-type", "content-disposition":
		v = encodeMediaType(value)
	case "from", "to", "cc", "bcc", "reply-to", "sender":
		v = encodeAddresses(value)
	default:
		v = mime.QEncoding.Encode("utf-8", value)
	}
	if v == "" {
		return f
	}
	return []byte(strings.TrimSpace(key) + ": " + v + eol)
}

// encodeMediaType writes a Content-Type or Content-Disposition value with
// its non-ASCII parameters encoded ("" if it can't be read).
func encodeMediaType(value string) string {
	t, params, err := mime.ParseMediaType(value)
	if err != nil {
		return ""
	}
	if n, ok := params["name"]; ok && !isASCII([]byte(n)) {
		params["name"] = mime.QEncoding.Encode("utf-8", n)
	}
	return mime.FormatMediaType(t, params) // other non-ASCII values as RFC 2231
}

// encodeAddresses writes an address list with its display names encoded
// ("" if it can't be read).
func encodeAddresses(value string) string {
	list, err := mail.ParseAddressList(value)
	if err != nil {
		return ""
	}
	parts := make([]string, len(list))
	for i, a := range list {
		parts[i] = a.String()
	}
	return strings.Join(parts, ", ")
}

// boundaryOf is the multipart boundary a Content-Type field declares.
func boundaryOf(f []byte) string {
	key, value, ok := strings.Cut(string(f), ":")
	if !ok || !strings.EqualFold(strings.TrimSpace(key), "content-type") {
		return ""
	}
	t, params, err := mime.ParseMediaType(unfold(value))
	if err != nil || !strings.HasPrefix(t, "multipart/") {
		return ""
	}
	return params["boundary"]
}

// opensPart reports whether line is a delimiter that a part's header
// follows: --boundary, not the closing --boundary--.
func opensPart(line []byte, boundaries []string) bool {
	for _, b := range boundaries {
		rest, ok := bytes.CutPrefix(line, []byte("--"+b))
		if ok && len(bytes.TrimRight(rest, " \t")) == 0 {
			return true
		}
	}
	return false
}

func unfold(v string) string {
	v = strings.ReplaceAll(v, "\r\n", "")
	v = strings.ReplaceAll(v, "\n", "")
	return strings.TrimSpace(v)
}

// splitLines splits b after each line break, keeping the breaks.
func splitLines(b []byte) [][]byte {
	var lines [][]byte
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			lines = append(lines, b)
			break
		}
		lines = append(lines, b[:i+1])
		b = b[i+1:]
	}
	return lines
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c > 127 {
			return false
		}
	}
	return true
}
