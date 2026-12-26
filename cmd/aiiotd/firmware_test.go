package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFirmwareCommands(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	run := func(args ...string) (string, error) {
		var out, errs bytes.Buffer
		cmd := newRootCmd()
		cmd.SetArgs(args)
		cmd.SetOut(&out)
		cmd.SetErr(&errs)
		err := cmd.ExecuteContext(t.Context())
		return strings.TrimSpace(out.String()), err
	}
	_, err := run("setup")
	require.NoError(t, err)
	_, err = run("product", "create", "--key", "toy", "--name", "Toy", "--category", "ai_toy")
	require.NoError(t, err)
	file := filepath.Join(dir, "fw.bin")
	require.NoError(t, os.WriteFile(file, []byte("image"), 0o600))

	_, err = run("firmware", "upload", file, "--product", "toy", "--version", "1.0.0")
	require.ErrorContains(t, err, "ESP application image")
	_, err = run("firmware", "upload", file, "--product", "nothing", "--version", "1.0.0")
	require.ErrorContains(t, err, "no product")
	// A toy installs ESP images only.
	_, err = run("firmware", "upload", file, "--product", "toy", "--version", "1.0.0", "--kind", "binary")
	require.Error(t, err)

	_, err = run("product", "create", "--key", "dtu", "--name", "DTU", "--category", "industrial_gateway")
	require.NoError(t, err)
	id, err := run("firmware", "upload", file, "--product", "dtu", "--version", "1.0.0", "--kind", "binary",
		"--notes", "en=First", "--release")
	require.NoError(t, err)
	list, err := run("firmware", "list")
	require.NoError(t, err)
	require.Contains(t, list, "released")
	_, err = run("firmware", "withdraw", id)
	require.NoError(t, err)
	_, err = run("firmware", "release", id)
	require.Error(t, err)
}
