package xiaozhi

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/tap"
	"github.com/hongheshan-svg/aiiot/internal/tap/taptest"
)

// What a check-in gives a toy to use MQTT with never reaches the bus.
func TestMQTTSettingsAreNeverShown(t *testing.T) {
	w := taptest.New(t, uuid.New(), uuid.New())
	a := &adapter{tap: w.Hub}
	x := exchange{at: time.Now(), header: http.Header{}, body: []byte(`{"protocol":{"features":{"mcp":true}}}`)}
	a.show(w.Tenant, w.ID, tap.KindCheckIn, "check-in", x, checkInBody, 200, otaResponse{
		MQTT: &mqttSettings{Endpoint: marker + ":8883", ClientID: marker, Username: marker,
			Password: marker, PublishTopic: "devices/" + marker + "/up"},
	})
	full, hidden := w.Sent(t)
	for _, got := range []string{full, hidden} {
		require.Contains(t, got, `"mqtt"`)
		require.NotContains(t, got, marker)
	}
}

// What the firmware looks for in the hello that opens the audio channel, key
// and nonce included, is shown or hidden on purpose.
func TestEveryFieldOfTheMQTTHelloIsConsidered(t *testing.T) {
	source, err := os.ReadFile(filepath.Join(reference, "main", "protocols", "mqtt_protocol.cc"))
	require.NoError(t, err)
	fields := regexp.MustCompile(`cJSON_GetObjectItem\(\w+, "([a-z_0-9]+)"\)`).FindAllStringSubmatch(string(source), -1)
	require.NotEmpty(t, fields)
	rule := messages["hello"].rule()
	for _, f := range fields {
		field := map[string]any{f[1]: 1}
		found := false
		for _, v := range []map[string]any{field, {"udp": field}, {"features": field}, {"audio_params": field}} {
			found = found || len(rule.Uncovered(v)) == 0
		}
		require.True(t, found, "the firmware reads %q", f[1])
	}
}
