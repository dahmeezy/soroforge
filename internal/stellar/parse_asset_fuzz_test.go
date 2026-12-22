package stellar

import (
	"testing"

	"github.com/stellar/go-stellar-sdk/keypair"
)

// FuzzParseAsset feeds arbitrary strings through the asset parser. Asset
// strings come straight from soroforge.yaml and the HTTP API, so the parser
// must reject bad input with an error rather than panic, whatever the string
// holds.
func FuzzParseAsset(f *testing.F) {
	issuer := keypair.MustRandom().Address()

	f.Add("native")
	f.Add("USDC:" + issuer)
	f.Add("LONGASSET12:" + issuer)
	f.Add("")
	f.Add(":")
	f.Add("USDC:")
	f.Add(":" + issuer)
	f.Add("USDC:not-an-address")
	f.Add("USDC:" + issuer + ":extra")
	f.Add("  native  ")
	f.Add("toolongassetcode:" + issuer)
	f.Add(string([]byte{0xff, 0x00, 0x13, 0x37}))

	f.Fuzz(func(_ *testing.T, s string) {
		// ParseAsset returns an error for anything it does not understand;
		// the only property that must hold for every input is that it does
		// not panic.
		_, _ = ParseAsset(s)
	})
}
