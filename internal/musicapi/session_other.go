//go:build !windows

package musicapi

// On Unix the session is protected by the private directory and file modes.
func ProtectSession(b []byte, _ bool) ([]byte, error) { return b, nil }
