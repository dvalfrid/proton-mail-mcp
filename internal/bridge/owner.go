package bridge

import (
	"path/filepath"
	"strings"
)

// Owner is the program that listens on Bridge's port.
type Owner struct {
	PID    uint32
	Path   string // the executable, if it could be read
	Signed bool   // a valid Authenticode signature, from any signer (Windows only)
	// Proton: that signature was made by Proton AG (Windows only).
	Proton bool
	// ProtectedDir: the executable is under Program Files, which only
	// administrators can write (Windows only).
	ProtectedDir bool
	// UpdateDir: the executable is where Bridge puts its own updates, in the
	// user's profile. Any program running as the user can write there
	// (Windows only).
	UpdateDir bool
}

const bridgeExe = "bridge.exe"

// TrustedBridge reports whether the owner is Proton Mail Bridge as far as
// can be told without asking the user: named bridge.exe, validly signed
// by Proton AG, and in a folder only administrators can write. A signature alone isn't
// enough: any signed program keeps its signature when copied somewhere and
// renamed bridge.exe (issue #71).
func (o Owner) TrustedBridge() bool {
	return o.ProtectedDir && o.signedBridge()
}

// ProtonBridge reports whether the owner is Proton's bridge.exe where
// Bridge is installed or where it puts its updates. It is enough to call
// the program Bridge, not to pin its certificate without asking: in the
// update folder another program could have planted a file next to it
// (TrustedBridge).
func (o Owner) ProtonBridge() bool {
	return (o.ProtectedDir || o.UpdateDir) && o.signedBridge()
}

func (o Owner) signedBridge() bool {
	return strings.EqualFold(filepath.Base(o.Path), bridgeExe) && o.Signed && o.Proton
}

// Describe says what is known about the program, for the owner.
func (o Owner) Describe() string {
	signed := "not validly signed"
	switch {
	case o.Signed && o.Proton:
		signed = "signed by Proton AG"
	case o.Signed:
		signed = "signed, but not by Proton AG"
	}
	where := "outside Program Files"
	switch {
	case o.ProtectedDir:
		where = "in Program Files"
	case o.UpdateDir:
		where = "in Bridge's update folder"
	}
	return o.Path + " (" + signed + ", " + where + ")"
}
