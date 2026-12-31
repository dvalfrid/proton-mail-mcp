package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// MaxMaxChanges caps the changes-per-run option the owner may set.
const MaxMaxChanges = 10000

// ErrConfirmSend means sending was to be switched on without the owner
// confirming it (issue #181).
var ErrConfirmSend = errors.New("switching sending on needs your confirmation")

// OptionValues are the owner's options as the Settings page and
// `proton-mail-mcp settings set` change them. "" for a folder means its
// default.
type OptionValues struct {
	AllowRemoteImages bool
	AttachmentDir     string
	OutboxDir         string
	MaxChanges        int
	AllowSend         bool
	// LabelColors maps label names to colors; nil for none.
	LabelColors map[string]string
	// TestChannel makes the update check offer release candidates.
	TestChannel bool
}

// OptionValues returns the options s holds, with the defaults where it
// holds none.
func (s Settings) OptionValues() OptionValues {
	v := OptionValues{AttachmentDir: s.AttachmentDir, OutboxDir: s.OutboxDir, MaxChanges: DefaultMaxChanges, LabelColors: s.LabelColors, TestChannel: s.UpdateChannel == ChannelTest}
	if s.AllowRemoteImages != nil {
		v.AllowRemoteImages = *s.AllowRemoteImages
	}
	if s.MaxChanges > 0 {
		v.MaxChanges = s.MaxChanges
	}
	if s.AllowSend != nil {
		v.AllowSend = *s.AllowSend
	}
	return v
}

// ApplyOptions checks v and returns saved with it written in, changing
// nothing else: never the user, the certificate or the password (which
// isn't in it). An option whose variable is in locked (set in .env or the
// environment instead) keeps its saved value. Switching sending on when it
// was off needs confirmSend. The Settings page and `settings set` both save
// through here, so they check the same way.
func ApplyOptions(saved Settings, v OptionValues, locked map[string]bool, confirmSend bool) (Settings, error) {
	v.AttachmentDir = strings.TrimSpace(v.AttachmentDir)
	v.OutboxDir = strings.TrimSpace(v.OutboxDir)
	switch {
	case v.MaxChanges < 1 || v.MaxChanges > MaxMaxChanges:
		return Settings{}, fmt.Errorf("changes per run must be a whole number from 1 to %d", MaxMaxChanges)
	case v.AttachmentDir != "" && !filepath.IsAbs(v.AttachmentDir):
		return Settings{}, errors.New("the attachment folder must be a full path, like D:\\Mail attachments")
	case v.OutboxDir != "" && !filepath.IsAbs(v.OutboxDir):
		return Settings{}, errors.New("the outbox folder must be a full path, like D:\\Mail to send")
	}
	colors, err := CheckLabelColors(v.LabelColors)
	if err != nil {
		return Settings{}, err
	}
	if saved.User == "" {
		return Settings{}, errors.New("set up Proton Mail MCP first: the options are saved with its settings")
	}
	if !locked[EnvAllowRemoteImages] {
		on := v.AllowRemoteImages
		saved.AllowRemoteImages = &on
	}
	if !locked[EnvAttachmentDir] {
		saved.AttachmentDir = ""
		if v.AttachmentDir != "" {
			saved.AttachmentDir = filepath.Clean(v.AttachmentDir)
		}
	}
	if !locked[EnvOutboxDir] {
		saved.OutboxDir = ""
		if v.OutboxDir != "" {
			saved.OutboxDir = filepath.Clean(v.OutboxDir)
		}
	}
	if !locked[EnvAllowSend] {
		wasOn := saved.AllowSend != nil && *saved.AllowSend
		if v.AllowSend && !wasOn && !confirmSend {
			return Settings{}, ErrConfirmSend
		}
		on := v.AllowSend
		saved.AllowSend = &on
	}
	if !locked[EnvUpdateChannel] {
		saved.UpdateChannel = ""
		if v.TestChannel {
			saved.UpdateChannel = ChannelTest
		}
	}
	if !locked[EnvLabelColors] {
		saved.LabelColors = colors
	}
	if !locked[EnvMaxChanges] {
		saved.MaxChanges = 0
		if v.MaxChanges != DefaultMaxChanges {
			saved.MaxChanges = v.MaxChanges
		}
	}
	return saved, nil
}

// SaveOptions writes the options into the settings file, changing nothing
// else in it. It reads the file under the lock, so what another program has
// just saved there, such as a withdrawn consent, is kept.
func SaveOptions(file string, v OptionValues, locked map[string]bool, confirmSend bool) error {
	unlock, err := LockSettings(file)
	if err != nil {
		return err
	}
	defer unlock()
	saved, err := ReadSettings(file)
	if err != nil {
		return err
	}
	if saved, err = ApplyOptions(saved, v, locked, confirmSend); err != nil {
		return err
	}
	return WriteSettings(file, saved)
}

// OptionKeys are the variables of the owner's options, which setup keeps
// (Settings.KeepOptions); ConnectionKeys are those setup writes itself.
var (
	OptionKeys     = []string{EnvAllowRemoteImages, EnvAttachmentDir, EnvOutboxDir, EnvMaxChanges, EnvAllowSend, EnvLabelColors, EnvUpdateChannel}
	ConnectionKeys = []string{EnvUser, EnvPassword, EnvHost, EnvIMAPPort, EnvSMTPPort, EnvCert}
)

// Locked returns the option variables that .env or the environment set,
// which override config.json.
func Locked(dotenv map[string]string, saved Settings) map[string]bool {
	out := map[string]bool{}
	for _, key := range OptionKeys {
		switch Origin(key, dotenv, saved) {
		case FromEnvironment, FromDotEnv:
			out[key] = true
		}
	}
	return out
}
