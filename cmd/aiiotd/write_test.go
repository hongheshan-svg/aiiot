package main

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPropertyValues(t *testing.T) {
	got, err := propertyValues([]string{"a=23.5", "b=true", "c=open", `d="5"`, "e=x=y"})
	require.NoError(t, err)
	require.Equal(t, map[string]json.RawMessage{
		"a": []byte("23.5"), "b": []byte("true"), "c": []byte(`"open"`), "d": []byte(`"5"`), "e": []byte(`"x=y"`),
	}, got)
	for _, bad := range [][]string{{"a"}, {"=1"}, {"a=1", "a=2"}} {
		_, err := propertyValues(bad)
		require.Error(t, err, "%v", bad)
	}
}
