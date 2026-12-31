//go:build windows

package bridge

import (
	"bytes"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// PortOwner reports which program listens on 127.0.0.1:port, whether its
// Authenticode signature is valid and Proton's, and whether it lies under
// Program Files or in Bridge's update folder.
// setup pins Bridge's certificate without asking only when all of that
// holds (Owner.TrustedBridge); otherwise the user decides. Pinning the
// certificate is what protects the password afterwards
// (docs/installation-research.md §C).
func PortOwner(port int) (Owner, error) {
	pid, err := listenerPID(port)
	if err != nil {
		return Owner{}, err
	}
	path, err := processPath(pid)
	if err != nil {
		return Owner{PID: pid}, err
	}
	signed, signer := signature(path)
	return Owner{PID: pid, Path: path, Signed: signed, Proton: isProton(signer),
		ProtectedDir: underProgramFiles(path), UpdateDir: inUpdateDir(path)}, nil
}

// isProton reports whether a code-signing certificate is Proton AG's, in
// Switzerland: the organization the issuer has verified.
func isProton(signer *x509.Certificate) bool {
	return signer != nil && slices.Equal(signer.Subject.Organization, []string{"Proton AG"}) &&
		slices.Equal(signer.Subject.Country, []string{"CH"})
}

// inUpdateDir reports whether path is <version>\bridge.exe in the folder
// Bridge updates itself into (docs/installation-research.md §A1). Like
// Program Files, the profile folder comes from Windows, not from the
// environment.
func inUpdateDir(path string) bool {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0)
	if err != nil || dir == "" {
		return false
	}
	return isUpdatePath(path, dir)
}

func isUpdatePath(path, appData string) bool {
	path = filepath.Clean(path)
	return strings.EqualFold(filepath.Base(path), bridgeExe) &&
		strings.EqualFold(filepath.Dir(filepath.Dir(path)), filepath.Join(appData, "protonmail", "bridge-v3", "updates"))
}

// underProgramFiles reports whether path is inside Program Files. The folder
// comes from Windows' known-folder API, not from the environment, which a
// program running as the user could change.
func underProgramFiles(path string) bool {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil || dir == "" {
		return false
	}
	return insideDir(path, dir)
}

var procGetExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const (
	afINET                   = 2
	tcpTableOwnerPIDListener = 3  // TCP_TABLE_OWNER_PID_LISTENER
	tcpRowSize               = 24 // MIB_TCPROW_OWNER_PID: six DWORDs
)

// listenerPID finds the process listening on 127.0.0.1:port (or on any
// address) in the IPv4 TCP table.
func listenerPID(port int) (uint32, error) {
	var size uint32
	// The first call reports the size needed.
	_, _, _ = procGetExtendedTCPTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, afINET, tcpTableOwnerPIDListener, 0) //nolint:gosec // G103: Win32 call; only size is used
	if size == 0 {
		return 0, errors.New("GetExtendedTcpTable returned no size")
	}
	buf := make([]byte, size)
	r, _, _ := procGetExtendedTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, afINET, tcpTableOwnerPIDListener, 0) //nolint:gosec // G103: Win32 call into a buffer of the size it asked for
	if r != 0 {
		return 0, fmt.Errorf("GetExtendedTcpTable: error %d", r)
	}
	n := binary.LittleEndian.Uint32(buf[0:4])
	for i := range n {
		row := buf[4+int(i)*tcpRowSize:]
		if len(row) < tcpRowSize {
			break
		}
		addr := row[4:8] // dwLocalAddr, network order
		// dwLocalPort: the port in network byte order in the low 16 bits.
		p := int(binary.BigEndian.Uint16(row[8:10]))
		loopbackOrAny := (addr[0] == 127 && addr[1] == 0 && addr[2] == 0 && addr[3] == 1) || binary.LittleEndian.Uint32(addr) == 0
		if p == port && loopbackOrAny {
			return binary.LittleEndian.Uint32(row[20:24]), nil
		}
	}
	return 0, fmt.Errorf("no process listens on port %d", port)
}

func processPath(pid uint32) (string, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", fmt.Errorf("open process %d: %w", pid, err)
	}
	defer func() { _ = windows.CloseHandle(h) }() // query-only handle
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf)) //nolint:gosec // G115: MAX_LONG_PATH fits in uint32
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "", fmt.Errorf("process %d path: %w", pid, err)
	}
	return windows.UTF16ToString(buf[:size]), nil
}

// signature asks WinVerifyTrust whether the file carries a valid
// Authenticode signature, and returns the signer's certificate from that
// same verification. No UI, no revocation check (offline is fine).
func signature(path string) (valid bool, signer *x509.Certificate) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, nil
	}
	file := windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: p}
	data := windows.WinTrustData{
		Size:                            uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:                        windows.WTD_UI_NONE,
		RevocationChecks:                windows.WTD_REVOKE_NONE,
		UnionChoice:                     windows.WTD_CHOICE_FILE,
		StateAction:                     windows.WTD_STATEACTION_VERIFY,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&file), //nolint:gosec // G103: the Win32 struct takes a pointer to the file info
	}
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	if err == nil {
		signer = signerOf(data.StateData)
	}
	data.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data) // releases the state
	return err == nil, signer
}

var (
	wintrust          = windows.NewLazySystemDLL("wintrust.dll")
	procProvData      = wintrust.NewProc("WTHelperProvDataFromStateData")
	procSignerInChain = wintrust.NewProc("WTHelperGetProvSignerFromChain")
	procCertInChain   = wintrust.NewProc("WTHelperGetProvCertFromChain")
)

// providerCert is the start of CRYPT_PROVIDER_CERT.
type providerCert struct {
	_    uint32 // cbStruct
	cert *windows.CertContext
}

// signerOf returns the certificate of the first signer in a verification's
// state, which is valid until the state is closed. The certificate is copied.
func signerOf(state windows.Handle) *x509.Certificate {
	for _, p := range []*windows.LazyProc{procProvData, procSignerInChain, procCertInChain} {
		if p.Find() != nil {
			return nil
		}
	}
	prov, _, _ := procProvData.Call(uintptr(state))
	if prov == 0 {
		return nil
	}
	sgnr, _, _ := procSignerInChain.Call(prov, 0, 0, 0)
	if sgnr == 0 {
		return nil
	}
	r, _, _ := procCertInChain.Call(sgnr, 0)
	if r == 0 {
		return nil
	}
	pc := *(**providerCert)(unsafe.Pointer(&r)) //nolint:gosec // G103: the Win32 call returns a pointer to the struct, owned by the state
	if pc.cert == nil || pc.cert.EncodedCert == nil {
		return nil
	}
	cert, err := x509.ParseCertificate(bytes.Clone(unsafe.Slice(pc.cert.EncodedCert, pc.cert.Length))) //nolint:gosec // G103: the certificate's bytes, of the length Windows gives
	if err != nil {
		return nil
	}
	return cert
}

// insideDir reports whether path is inside dir, comparing as Windows does:
// case-insensitive, and only at a separator, so "C:\Program Files Evil"
// is not inside "C:\Program Files".
func insideDir(path, dir string) bool {
	path, dir = strings.ToLower(filepath.Clean(path)), strings.ToLower(filepath.Clean(dir))
	return strings.HasPrefix(path, strings.TrimRight(dir, `\/`)+`\`)
}
