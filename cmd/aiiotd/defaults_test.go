package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// A toy created with a model of its own takes the category's defaults when the
// operator asks, once.
func TestProductSetCategoryDefaults(t *testing.T) {
	t.Setenv("AIIOT_DATA_DIR", t.TempDir())
	must := func(args ...string) map[string]any {
		t.Helper()
		out, err := run(append(args, "--json")...)
		require.NoError(t, err, "%s", out)
		m := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(out[slices.Index([]byte(out), '{'):]), &m), "%s", out)
		return m
	}
	must("setup")
	file := filepath.Join(t.TempDir(), "model.json")
	require.NoError(t, os.WriteFile(file,
		[]byte(`{"properties":[{"id":"volume","type":"int","access":"r"}]}`), 0o600))
	must("product", "create", "--name", "Old toy", "--key", "old", "--model-file", file)

	added := must("product", "set", "old", "--category-defaults")["added"].(map[string]any)
	require.Equal(t, []any{"brightness", "battery"}, added["properties"])
	require.Equal(t, []any{"volume"}, added["reads"])
	require.Empty(t, added["writes"], "a property that cannot be set gets no write")
	require.Len(t, added["services"], 4)

	for name, list := range must("product", "set", "old", "--category-defaults")["added"].(map[string]any) {
		require.Empty(t, list, name)
	}
	out, err := run("product", "set", "old", "--category-defaults")
	require.NoError(t, err)
	require.Contains(t, out, "nothing was missing")
}
