//go:build windows

package bridge

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestIsUpdatePath(t *testing.T) {
	t.Parallel()
	appData := `C:\Users\someone\AppData\Roaming`
	for path, want := range map[string]bool{
		appData + `\protonmail\bridge-v3\updates\3.27.3\bridge.exe`:         true,
		appData + `\ProtonMail\Bridge-v3\updates\3.27.3\Bridge.exe`:         true,
		appData + `\protonmail\bridge-v3\updates\bridge.exe`:                false,
		appData + `\protonmail\bridge-v3\updates\3.27.3\x\bridge.exe`:       false,
		appData + `\protonmail\bridge-v3\updates\3.27.3\other.exe`:          false,
		appData + `\protonmail\bridge-v3\updates\3.27.3\..\..\x\bridge.exe`: false,
		`D:\protonmail\bridge-v3\updates\3.27.3\bridge.exe`:                 false,
	} {
		if got := isUpdatePath(path, appData); got != want {
			t.Errorf("isUpdatePath(%q) = %v, want %v", path, got, want)
		}
	}
}

// The signer is read from the verified signature: Windows' own Explorer is
// Microsoft's, not Proton's, and an unsigned file has none.
func TestSignature(t *testing.T) {
	t.Parallel()
	dir, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		t.Fatal(err)
	}
	valid, signer := signature(filepath.Join(dir, "explorer.exe"))
	if !valid || signer == nil || len(signer.Subject.Organization) != 1 || signer.Subject.Organization[0] != "Microsoft Corporation" || isProton(signer) {
		t.Errorf("explorer.exe: valid %v, signer %v", valid, signer)
	}
	unsigned := filepath.Join(t.TempDir(), "bridge.exe")
	if err := os.WriteFile(unsigned, []byte("MZ not a program"), 0o600); err != nil {
		t.Fatal(err)
	}
	if valid, signer := signature(unsigned); valid || signer != nil {
		t.Errorf("unsigned: valid %v, signer %v", valid, signer)
	}
}

func TestIsProton(t *testing.T) {
	t.Parallel()
	for want, name := range map[bool]pkix.Name{
		true:  {Organization: []string{"Proton AG"}, Country: []string{"CH"}},
		false: {Organization: []string{"Proton AG Ltd"}, Country: []string{"CH"}, CommonName: "Proton AG"},
	} {
		if got := isProton(&x509.Certificate{Subject: name}); got != want {
			t.Errorf("isProton(%v) = %v", name, got)
		}
	}
	if isProton(&x509.Certificate{Subject: pkix.Name{Organization: []string{"Proton AG"}, Country: []string{"US"}}}) || isProton(nil) {
		t.Error("another country, or no signer, counted as Proton")
	}
}

func TestInsideDir(t *testing.T) {
	t.Parallel()
	dir := `C:\Program Files`
	for path, want := range map[string]bool{
		`C:\Program Files\Proton AG\Proton Mail Bridge\bridge.exe`: true,
		`c:\program files\proton ag\bridge.exe`:                    true,
		`C:\Program Files Evil\bridge.exe`:                         false,
		`C:\Users\someone\AppData\Local\Temp\bridge.exe`:           false,
		`C:\Program Files\..\Users\someone\bridge.exe`:             false,
		`C:\Program Files`: false,
	} {
		if got := insideDir(path, dir); got != want {
			t.Errorf("insideDir(%q) = %v, want %v", path, got, want)
		}
	}
}

// The real Program Files folder, from Windows, holds this machine's own
// programs; a temp folder does not.
func TestUnderProgramFiles(t *testing.T) {
	t.Parallel()
	if underProgramFiles(t.TempDir() + `\bridge.exe`) {
		t.Error("a temp folder counted as Program Files")
	}
}
