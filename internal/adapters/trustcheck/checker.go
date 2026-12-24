// Package trustcheck adapts trusted-key files to the session replay trust port.
package trustcheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/nilstate/scafld/v2/internal/core/receipt"
	"github.com/nilstate/scafld/v2/internal/core/trust"
)

// Checker validates receipt signatures against trusted-key lifecycle metadata.
type Checker struct {
	load func() (trust.TrustedKeys, error)
}

// FromFile defers all key I/O until replay encounters a receipt. All entries
// checked through this store share the same key snapshot or load error.
func FromFile(path string) Checker {
	return Checker{load: sync.OnceValues(func() (trust.TrustedKeys, error) {
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return trust.TrustedKeys{}, fmt.Errorf("read trusted keys: %w", err)
		}
		return trust.ParseTrustedKeys(data)
	})}
}

// FromRoot resolves configuredPath below root unless it is absolute.
func FromRoot(root string, configuredPath string) Checker {
	if strings.TrimSpace(root) == "" {
		root = "."
	}
	path := strings.TrimSpace(configuredPath)
	if path == "" {
		path = ".scafld/trusted-keys.json"
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, filepath.FromSlash(path))
	}
	return FromFile(path)
}

// CheckReceiptTrust implements session.ReceiptTrustChecker.
func (c Checker) CheckReceiptTrust(envelope receipt.Envelope) error {
	if c.load == nil {
		return fmt.Errorf("missing receipt trust source")
	}
	keys, err := c.load()
	if err != nil {
		return err
	}
	_, err = keys.ActiveKeyAt(envelope.Signature.KeyID, envelope.Body.MintedAt)
	return err
}
