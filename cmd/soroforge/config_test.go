package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/soroworks/soroforge/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const configShowFixture = `version: 1
default_network: testnet
networks:
  testnet:
    rpc_url: https://soroban-testnet.stellar.org
    passphrase: "Test SDF Network ; September 2015"
contracts:
  counter:
    wasm: ./target/wasm32v1-none/release/counter.wasm
`

// captureStdout runs fn with os.Stdout redirected and returns what was
// written. It makes CLI output assertions possible without a subprocess.
func captureStdout(t *testing.T, fn func() error) string {
	t.Helper()

	r, w, err := os.Pipe()
	require.NoError(t, err)
	previous := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = previous }()

	runErr := fn()

	require.NoError(t, w.Close())
	captured, readErr := io.ReadAll(r)
	require.NoError(t, readErr)
	require.NoError(t, r.Close())
	require.NoError(t, runErr)

	return string(captured)
}

// runCLI executes the root command with args and returns everything written to
// stdout. The global flags are reset first so one test cannot leak into the
// next.
func runCLI(t *testing.T, args ...string) string {
	t.Helper()
	flags = globalFlags{}

	return captureStdout(t, func() error {
		cmd := newRootCmd()
		cmd.SetArgs(args)
		return cmd.Execute()
	})
}

func writeConfigShowFixture(t *testing.T) (dir, path string) {
	t.Helper()
	dir = t.TempDir()
	path = filepath.Join(dir, "soroforge.yaml")
	require.NoError(t, os.WriteFile(path, []byte(configShowFixture), 0o600))
	return dir, path
}

func TestConfigShowPrintsResolvedConfigAndNeverPrintsSecrets(t *testing.T) {
	const (
		secret = "SFAKESECRETTHATMUSTNEVERAPPEARINOUTPUT"
		dbURL  = "postgres://user:hunter2@localhost:5432/soroforge"
		token  = "super-secret-api-token"
	)
	t.Setenv(config.EnvSecretKey, secret)
	t.Setenv(config.EnvDatabaseURL, dbURL)
	t.Setenv(config.EnvAPIToken, token)

	dir, path := writeConfigShowFixture(t)
	out := runCLI(t, "config", "show", "--config", path)

	// The resolved parts a deploy would actually use.
	assert.Contains(t, out, "testnet")
	assert.Contains(t, out, "https://soroban-testnet.stellar.org")
	assert.Contains(t, out, filepath.Join(dir, "target/wasm32v1-none/release/counter.wasm"),
		"WASM paths must be printed resolved and absolute")

	// Secrets are summarised by presence only.
	assert.Contains(t, out, "(set)")
	assert.Contains(t, out, "(unset)")
	for _, secretValue := range []string{secret, dbURL, token, "hunter2"} {
		assert.NotContains(t, out, secretValue, "the secret value must never be printed")
	}
}

func TestConfigShowJSONMatchesTheTextAndRedactsSecrets(t *testing.T) {
	const secret = "SFAKESECRETTHATMUSTNEVERAPPEARINOUTPUT"
	t.Setenv(config.EnvSecretKey, secret)
	t.Setenv(config.EnvDatabaseURL, "")

	dir, path := writeConfigShowFixture(t)
	out := runCLI(t, "config", "show", "--config", path, "--json")

	var view resolvedConfig
	require.NoError(t, json.Unmarshal([]byte(out), &view))

	assert.Equal(t, "testnet", view.DefaultNetwork)
	assert.Equal(t, path, view.Path)
	require.Contains(t, view.Networks, "testnet")
	assert.Equal(t, "https://soroban-testnet.stellar.org", view.Networks["testnet"].RPCURL)

	require.Contains(t, view.Contracts, "counter")
	assert.Equal(t, "./target/wasm32v1-none/release/counter.wasm",
		view.Contracts["counter"].Wasm)
	assert.Equal(t,
		filepath.Join(dir, "target/wasm32v1-none/release/counter.wasm"),
		view.Contracts["counter"].ResolvedWasm)

	assert.Equal(t, "(set)", view.Environment[config.EnvSecretKey])
	assert.Equal(t, "(unset)", view.Environment[config.EnvDatabaseURL])
	assert.NotContains(t, out, secret)
}

func runConfigShowWithSetOut(t *testing.T, args ...string) string {
	t.Helper()
	saved := flags
	t.Cleanup(func() { flags = saved })
	flags = globalFlags{}

	var buf bytes.Buffer
	leaked := captureStdout(t, func() error {
		cmd := newRootCmd()
		cmd.SetOut(&buf)
		cmd.SetArgs(append([]string{"config", "show"}, args...))
		return cmd.Execute()
	})
	assert.Empty(t, leaked, "config show must write only to cmd.OutOrStdout()")
	return buf.String()
}

func TestConfigShowIncludesAllContractAndNetworkFields(t *testing.T) {
	const ctorEnvSecret = "ctor-secret-value-must-not-expand"
	t.Setenv("SF_TEST_CTOR_SECRET", ctorEnvSecret)

	dir := t.TempDir()
	path := filepath.Join(dir, "soroforge.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`version: 1
default_network: testnet
networks:
  testnet:
    rpc_url: https://soroban-testnet.stellar.org
    passphrase: "Test SDF Network ; September 2015"
    friendbot_url: https://friendbot.stellar.org
    protected: false
  mainnet:
    rpc_url: https://mainnet.sorobanrpc.com
    passphrase: "Public Global Stellar Network ; September 2015"
    protected: true
contracts:
  sac:
    asset: native
    build_command: echo build-sac
  legacy:
    wasm: ./legacy.wasm
    init_fn: initialize
    build_command: cargo build --release
  token:
    wasm: ./token.wasm
    build_command: make build
    constructor_args:
      - {type: u32, value: 7}
      - {type: string, value: "${SF_TEST_CTOR_SECRET}"}
`), 0o600))

	text := runConfigShowWithSetOut(t, "--config", path)
	for _, want := range []string{
		"FRIENDBOT",
		"PROTECTED",
		"https://friendbot.stellar.org",
		"true",
		"false",
		"ASSET",
		"INIT FN",
		"BUILD COMMAND",
		"CONSTRUCTOR ARGS",
		"native",
		"echo build-sac",
		"initialize",
		"cargo build --release",
		"make build",
		`[{"type":"u32","value":7},{"type":"string","value":"${SF_TEST_CTOR_SECRET}"}]`,
	} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, ctorEnvSecret, "constructor_args must not expand environment variables")

	rawJSON := runConfigShowWithSetOut(t, "--config", path, "--json")
	require.True(t, json.Valid([]byte(rawJSON)))
	assert.NotContains(t, rawJSON, ctorEnvSecret)

	var view resolvedConfig
	require.NoError(t, json.Unmarshal([]byte(rawJSON), &view))

	require.Contains(t, view.Networks, "testnet")
	assert.Equal(t, "https://friendbot.stellar.org", view.Networks["testnet"].FriendbotURL)
	assert.False(t, view.Networks["testnet"].Protected)

	require.Contains(t, view.Networks, "mainnet")
	assert.Empty(t, view.Networks["mainnet"].FriendbotURL)
	assert.True(t, view.Networks["mainnet"].Protected)

	require.Contains(t, view.Contracts, "sac")
	assert.Equal(t, "native", view.Contracts["sac"].Asset)
	assert.Equal(t, "echo build-sac", view.Contracts["sac"].BuildCommand)
	assert.Empty(t, view.Contracts["sac"].Wasm)
	assert.Empty(t, view.Contracts["sac"].ResolvedWasm)

	require.Contains(t, view.Contracts, "legacy")
	assert.Equal(t, "initialize", view.Contracts["legacy"].InitFunc)
	assert.Equal(t, "cargo build --release", view.Contracts["legacy"].BuildCommand)
	assert.Equal(t, filepath.Join(dir, "legacy.wasm"), view.Contracts["legacy"].ResolvedWasm)

	require.Contains(t, view.Contracts, "token")
	assert.Equal(t, "make build", view.Contracts["token"].BuildCommand)
	require.Len(t, view.Contracts["token"].ConstructorArgs, 2)
	assert.Equal(t, "u32", view.Contracts["token"].ConstructorArgs[0].Type)
	assert.Equal(t, "string", view.Contracts["token"].ConstructorArgs[1].Type)
	argsJSON, err := config.ArgsToJSON(view.Contracts["token"].ConstructorArgs)
	require.NoError(t, err)
	assert.Equal(t, `[{"type":"u32","value":7},{"type":"string","value":"${SF_TEST_CTOR_SECRET}"}]`, argsJSON)

	var rawMap map[string]any
	require.NoError(t, json.Unmarshal([]byte(rawJSON), &rawMap))
	contractsMap := rawMap["contracts"].(map[string]any)
	sacMap := contractsMap["sac"].(map[string]any)
	assert.NotContains(t, sacMap, "wasm")
	assert.NotContains(t, sacMap, "resolved_wasm")
	assert.Equal(t, "native", sacMap["asset"])
}

func TestConfigShowMinimalConfigOmitsUnsetOptionalFieldsAndKeepsExistingFields(t *testing.T) {
	dir, path := writeConfigShowFixture(t)

	rawJSON := runConfigShowWithSetOut(t, "--config", path, "--json")
	require.True(t, json.Valid([]byte(rawJSON)))

	var rawMap map[string]any
	require.NoError(t, json.Unmarshal([]byte(rawJSON), &rawMap))

	assert.Equal(t, path, rawMap["config_path"])
	assert.Equal(t, "testnet", rawMap["default_network"])

	networksMap := rawMap["networks"].(map[string]any)
	testnetMap := networksMap["testnet"].(map[string]any)
	assert.Equal(t, "https://soroban-testnet.stellar.org", testnetMap["rpc_url"])
	assert.Equal(t, "Test SDF Network ; September 2015", testnetMap["passphrase"])
	for _, omitted := range []string{"sorovault_url", "friendbot_url", "protected"} {
		assert.NotContains(t, testnetMap, omitted)
	}

	contractsMap := rawMap["contracts"].(map[string]any)
	counterMap := contractsMap["counter"].(map[string]any)
	assert.Equal(t, "./target/wasm32v1-none/release/counter.wasm", counterMap["wasm"])
	assert.Equal(t, filepath.Join(dir, "target/wasm32v1-none/release/counter.wasm"), counterMap["resolved_wasm"])
	assert.Equal(t, "upgrade", counterMap["upgrade_fn"])
	for _, omitted := range []string{"salt", "asset", "build_command", "constructor_args", "init_fn"} {
		assert.NotContains(t, counterMap, omitted)
	}

	// Additive ordering check for existing fields.
	assert.Less(t, strings.Index(rawJSON, `"rpc_url"`), strings.Index(rawJSON, `"passphrase"`))
	assert.Less(t, strings.Index(rawJSON, `"wasm"`), strings.Index(rawJSON, `"resolved_wasm"`))
	assert.Less(t, strings.Index(rawJSON, `"resolved_wasm"`), strings.Index(rawJSON, `"upgrade_fn"`))
}
