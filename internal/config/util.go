package config

import (
	"bytes"
	"io"
	"os/exec"
	"strings"
)

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

// lookPwsh reports whether pwsh is on PATH.
func lookPwsh() (string, error) { return exec.LookPath("pwsh") }

// splitFields splits a shell prefix on whitespace, honouring double quotes so a
// path like "C:\Program Files\x\y.exe" can be expressed.
func splitFields(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
		case (r == ' ' || r == '\t') && !inQuote:
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}
