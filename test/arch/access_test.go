package arch

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Who may reach a device is decided in internal/device alone, and whatever
// changes a binding goes through its changeHands. So only the files listed here
// use the bindings otherwise, none of them to decide access.
var bindingUsers = map[string]string{
	"internal/capability/voice/enrolment/service.go": "finds the owner of a device, whose family it hears",
	"internal/voiceprint/voiceprint.go":              "finds the devices of an account whose voice lock nobody can open any more",
	"internal/account/account.go":                    "lists the bindings that account deletion unbinds",
	"internal/api/adminapi/appusers.go":              "shows an operator a user's devices",
	"internal/api/adminapi/devices.go":               "tells an operator whether a device is bound",
	"internal/capability/voice/archive.go":           "locks the owner's binding while a conversation is saved",
	"internal/capability/voice/settings.go":          "reads the owner for the settings of a device",
	"internal/chat/admin.go":                         "selects conversations for an operator",
}

func TestOnlyDeviceDecidesAccess(t *testing.T) {
	const binding = module + "internal/infra/store/ent/devicebinding"
	seen := map[string]bool{}
	for _, root := range []string{"../../internal", "../../cmd"} {
		require.NoError(t, filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
			name := strings.TrimPrefix(filepath.ToSlash(path), "../../")
			switch {
			case err != nil:
				return err
			case e.IsDir() && (name == "internal/device" || name == "internal/infra/store"):
				return filepath.SkipDir
			case e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go"):
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, i := range f.Imports {
				if p, _ := strconv.Unquote(i.Path.Value); p == binding {
					require.Contains(t, bindingUsers, name, "use internal/device to decide access")
					seen[name] = true
				}
			}
			return nil
		}))
	}
	require.Len(t, seen, len(bindingUsers), "remove the entries that are not needed any more")
}
