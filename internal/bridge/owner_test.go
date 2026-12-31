package bridge

import (
	"path/filepath"
	"testing"
)

// A signature alone doesn't make a program Bridge: any signed program can be
// copied somewhere and renamed bridge.exe (issue #71).
func TestTrustedBridge(t *testing.T) {
	t.Parallel()
	exe := filepath.Join("Proton AG", "Proton Mail Bridge", "bridge.exe")
	tests := []struct {
		name string
		o    Owner
		want bool // TrustedBridge
		ours bool // ProtonBridge
	}{
		{"signed, in Program Files", Owner{Path: exe, Signed: true, Proton: true, ProtectedDir: true}, true, true},
		{"in the update folder", Owner{Path: exe, Signed: true, Proton: true, UpdateDir: true}, false, true},
		{"another signer in the update folder", Owner{Path: exe, Signed: true, UpdateDir: true}, false, false},
		{"another signer, in Program Files", Owner{Path: exe, Signed: true, ProtectedDir: true}, false, false},
		{"signed, elsewhere", Owner{Path: exe, Signed: true, Proton: true}, false, false},
		{"unsigned, in Program Files", Owner{Path: exe, ProtectedDir: true}, false, false},
		{"another name", Owner{Path: filepath.Join("x", "node.exe"), Signed: true, Proton: true, ProtectedDir: true}, false, false},
	}
	for _, tt := range tests {
		if got := tt.o.TrustedBridge(); got != tt.want {
			t.Errorf("%s: TrustedBridge = %v, want %v", tt.name, got, tt.want)
		}
		if got := tt.o.ProtonBridge(); got != tt.ours {
			t.Errorf("%s: ProtonBridge = %v, want %v", tt.name, got, tt.ours)
		}
	}
}
