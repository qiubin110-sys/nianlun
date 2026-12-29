// Package config loads nianlun.json: the list of things this machine watches.
//
// Deliberately zero-dependency. The config is JSON rather than TOML so that the
// binary can be built with nothing but the Go standard library, forever.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
)

// Object is one thing being watched. Cmd is an external command whose stdout
// is the object's current state; nianlun never knows how the bytes were
// obtained. That is the whole extension protocol.
type Object struct {
	// Name is a short stable slug. It names the snapshot directory, so it must
	// not contain path separators. Renaming it starts a new history.
	Name string `json:"name"`

	// Cmd is run through the configured shell. Its stdout is the snapshot.
	// Exit code decides whether the snapshot is trustworthy (see RequiredOK).
	Cmd string `json:"cmd"`

	// TimeoutSec caps a single run. 0 means use the top-level default.
	TimeoutSec int `json:"timeout_sec,omitempty"`

	// RequiredOK: when true (default), a non-zero exit code means "do not
	// record", so a flaky network does not get mistaken for a real change.
	// Set false for commands that legitimately exit non-zero with useful output.
	RequiredOK *bool `json:"required_ok,omitempty"`

	// Note is human context, copied into the journal the first time this
	// object is seen. Cheap place to explain why you care.
	Note string `json:"note,omitempty"`
}

// Config is the whole file.
type Config struct {
	// Shell is the argv prefix used to run Cmd, split on spaces.
	// Empty means a platform default (pwsh/powershell on Windows, sh elsewhere).
	Shell string `json:"shell,omitempty"`

	// TimeoutSec is the default per-object timeout.
	TimeoutSec int `json:"timeout_sec,omitempty"`

	Objects []Object `json:"objects"`
}

// DefaultShell returns the shell prefix for the current platform. pwsh is
// preferred on Windows because Windows PowerShell 5.1 writes non-ASCII output
// in the OEM code page, which would corrupt every Chinese snapshot.
func DefaultShell() []string {
	if runtime.GOOS == "windows" {
		if _, err := lookPwsh(); err == nil {
			return []string{"pwsh", "-NoProfile", "-NonInteractive", "-Command"}
		}
		return []string{"powershell", "-NoProfile", "-NonInteractive", "-Command"}
	}
	return []string{"sh", "-c"}
}

// Load reads and validates a config file.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	dec := json.NewDecoder(bytesReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if c.TimeoutSec <= 0 {
		c.TimeoutSec = 120
	}
	if len(c.Objects) == 0 {
		return nil, errors.New(path + ": objects is empty; nothing to watch")
	}
	seen := map[string]bool{}
	for i := range c.Objects {
		o := &c.Objects[i]
		if o.Name == "" {
			return nil, fmt.Errorf("%s: objects[%d].name is required", path, i)
		}
		if seen[o.Name] {
			return nil, fmt.Errorf("%s: duplicate object name %q", path, o.Name)
		}
		seen[o.Name] = true
		if containsAny(o.Name, `/\:*?"<>|`) {
			return nil, fmt.Errorf("%s: object name %q contains a path-unsafe character", path, o.Name)
		}
		if o.Cmd == "" {
			return nil, fmt.Errorf("%s: object %q has empty cmd", path, o.Name)
		}
		if o.TimeoutSec <= 0 {
			o.TimeoutSec = c.TimeoutSec
		}
		if o.RequiredOK == nil {
			t := true
			o.RequiredOK = &t
		}
	}
	return &c, nil
}

// ShellArgs splits the configured shell prefix.
func (c *Config) ShellArgs() []string {
	if c.Shell == "" {
		return DefaultShell()
	}
	return splitFields(c.Shell)
}

func containsAny(s, set string) bool {
	for _, r := range set {
		for _, c := range s {
			if c == r {
				return true
			}
		}
	}
	return false
}
