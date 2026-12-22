package stellar

import (
	"strings"
	"testing"

	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/strkey"
)

// FuzzContractAddress feeds arbitrary strings through the contract ID parser.
// Contract IDs come straight from soroforge.yaml and the HTTP API, so the
// parser must reject bad input with an error rather than panic, whatever the
// string holds.
func FuzzContractAddress(f *testing.F) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 1)
	}
	valid, err := strkey.Encode(strkey.VersionByteContract, raw)
	if err != nil {
		f.Fatalf("build contract address seed: %v", err)
	}
	account := keypair.MustRandom().Address()

	f.Add(valid)
	f.Add("")
	f.Add(account)
	f.Add(valid[:len(valid)/2])
	f.Add(strings.ToLower(valid))
	f.Add("C" + strings.Repeat("0", 55))
	f.Add("  " + valid + "  ")
	f.Add(string([]byte{0xff, 0x00, 0x13, 0x37}))

	f.Fuzz(func(_ *testing.T, s string) {
		// ContractAddress returns an error for anything that is not a C...
		// strkey holding 32 bytes; the only property that must hold for
		// every input is that it does not panic.
		_, _ = ContractAddress(s)
	})
}
