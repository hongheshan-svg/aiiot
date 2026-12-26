package tap

// What an independent review got past the cleaning, and must not again.

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

const planted = "zqPLANTqz"

func TestSecretNames(t *testing.T) {
	for _, name := range []string{"wifiPwd", "claimCode", "accessKey", "APIKey", "otp", "wifi-pwd", "client_id", "clientId",
		"uuid", "ssid", "wifiSSID", "bssid", "wifi_name", "userOTP", "activationCode", "private_key", "code", "gpio_pin", "wifipwd"} {
		require.True(t, SecretName(name), name)
	}
	for _, name := range []string{"status_code", "errorCode", "keyboard", "monkey", "classid", "volume", "spinner", "author"} {
		require.False(t, SecretName(name), name)
	}
}

func TestSecretsInWords(t *testing.T) {
	for _, s := range []string{
		"password is " + planted, "the Password is: two words " + planted, "密码：" + planted, "密码是 " + planted,
		`pwd="correct horse ` + planted + `"`, "验证码为" + planted, "claim code: 12 " + planted, "OTP is " + planted,
		"SSID: My Home " + planted, "Wi-Fi name is " + planted, "access key = " + planted,
	} {
		require.NotContains(t, Scrub(s), planted, s)
	}
	require.Equal(t, "password is <redacted>\nvolume is 3", Scrub("password is a b\nvolume is 3"))
	require.Equal(t, "the footprint: 3", Scrub("the footprint: 3"))
}

// A number under a secret name is a secret too, whoever may read
// conversations; names that nothing declares are conversation.
func TestSecretsAndNamesOfResults(t *testing.T) {
	var tools Tools
	for _, payload := range []string{
		`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"{\"otp\":918273,\"wifiPwd\":918273}"}]}}`,
		`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"{\"` + planted + `\":1}"}]}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"t","arguments":{"` + planted + `":1}}}`,
		`{"jsonrpc":"2.0","id":1,"error":{"code":1,"message":"` + planted + `"}}`,
		`{"jsonrpc":"2.0","method":"` + planted + `"}`,
		`{"jsonrpc":"2.0","` + planted + `":1}`,
	} {
		e := MCP([]byte(payload), &tools)
		public, full := render(e.Body, true)
		require.NotContains(t, string(public)+e.Name, planted, payload)
		require.NotContains(t, string(public), "918273", payload)
		require.NotContains(t, string(full), "918273", payload)
	}
	public, full := render(Shape(map[string]any{planted: json.Number("1"), planted + "2": "x"}), true)
	require.JSONEq(t, `{"<field 1>":"<number>","<field 2>":"<string, 1>"}`, string(public))
	require.Contains(t, string(full), planted)
}

// What a second review got past.
func TestMoreSecretNames(t *testing.T) {
	for _, name := range []string{"Passw0rd", "wifi_pass", "pairCode", "bind_code", "one_time_code", "pass", "密码", "wifi密码",
		"密碼", "口令", "验证码", "激活码", "认领码", "配对码", "绑定码", "令牌", "密钥"} {
		require.True(t, SecretName(name), name)
	}
	for _, name := range []string{"bypass", "passed", "compass", "pass_count"} {
		require.False(t, SecretName(name), name)
	}
}

func TestMoreSecretsInWords(t *testing.T) {
	for _, s := range []string{
		"password was " + planted, "the password " + planted, "pass word " + planted, "PIN: " + planted, "pin is " + planted,
		"激活码 " + planted, "激活码" + planted, "密码设置为" + planted, "密碼：" + planted, "password＝" + planted,
		"password:\r" + planted, "password: a\r" + planted, "passw0rd " + planted,
	} {
		require.NotContains(t, Scrub(s), planted, s)
	}
	for _, s := range []string{"spinning 3", "the gpio is 4", "a passenger", "请输入密码"} {
		require.Equal(t, s, Scrub(s))
	}
}

func TestMCPErrorCodeIsNoFreeText(t *testing.T) {
	e := MCP([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":"it is `+planted+`","message":"x"}}`), &Tools{})
	public, full := render(e.Body, true)
	require.NotContains(t, string(public)+string(full), planted)
}
