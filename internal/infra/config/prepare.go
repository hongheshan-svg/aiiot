package config

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	secretsFile = "secrets.json"
	nodeIDFile  = "node_id"
)

// secretsOnDisk uses plain strings: Secret would persist as "[REDACTED]".
type secretsOnDisk struct {
	MasterKey string `json:"master_key,omitempty"`
	JWTSecret string `json:"jwt_secret,omitempty"`
}

// Prepare fills in what has to exist before a node starts: the data directory,
// the node ID and, for a standalone [all] process, the security secrets.
// Generated values are stored under data_dir and reused on later starts. Call
// it once on a configuration returned by Load.
func (c *Config) Prepare() error {
	if err := os.MkdirAll(c.DataDir, 0o700); err != nil {
		return fmt.Errorf("config: create data_dir: %w", err)
	}
	if err := c.ensureNodeID(); err != nil {
		return fmt.Errorf("config: node.id: %w", err)
	}
	if !c.Distributed() {
		if err := c.ensureSecrets(); err != nil {
			return fmt.Errorf("config: secrets: %w", err)
		}
	}
	return c.Validate()
}

func (c *Config) ensureNodeID() error {
	if c.Node.ID != "" {
		return nil
	}
	// Cluster nodes may share an image or volume, so their ID is not persisted.
	persist := c.Mode == ModeStandalone
	path := filepath.Join(c.DataDir, nodeIDFile)
	if persist {
		b, err := os.ReadFile(path)
		if err == nil {
			id := strings.TrimSpace(string(b))
			if !nodeIDPattern.MatchString(id) {
				return fmt.Errorf("%s does not hold a valid node ID; fix or delete it", path)
			}
			c.Node.ID = id
			return nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	id := newNodeID()
	if persist {
		if err := writeFileAtomic(path, []byte(id+"\n")); err != nil {
			return err
		}
	}
	c.Node.ID = id
	return nil
}

func newNodeID() string {
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	host = strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, host), "-")
	if host == "" {
		host = "node"
	}
	if len(host) > 48 {
		host = host[:48]
	}
	return host + "-" + hex.EncodeToString(randomBytes(4))
}

func (c *Config) ensureSecrets() error {
	if c.Security.MasterKey != "" && c.Security.JWTSecret != "" {
		return nil
	}
	path := filepath.Join(c.DataDir, secretsFile)
	var s secretsOnDisk
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		// Never regenerate over an unreadable file: losing the master key makes
		// everything sealed with it unrecoverable. The JSON error is not
		// wrapped, since it can quote the content.
		if json.Unmarshal(b, &s) != nil {
			return fmt.Errorf("%s is not valid JSON; restore it from a backup", path)
		}
		if err := os.Chmod(path, 0o600); err != nil {
			return err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	changed := false
	fill := func(dst *Secret, stored *string) {
		if *dst != "" {
			return
		}
		if *stored == "" {
			*stored = base64.StdEncoding.EncodeToString(randomBytes(32))
			changed = true
		}
		*dst = Secret(*stored)
	}
	fill(&c.Security.MasterKey, &s.MasterKey)
	fill(&c.Security.JWTSecret, &s.JWTSecret)
	if !changed {
		return nil
	}
	out, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(out, '\n'))
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails: crypto/rand aborts the process instead
	return b
}

// writeFileAtomic writes a 0600 file that is either complete or absent.
func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*") // created 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // no-op after the rename
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
