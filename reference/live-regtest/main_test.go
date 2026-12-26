package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Smoke only. This checks the portable adapter's CLI arguments and stdout
// decoding, not any Bitcoin/RGB protocol or wallet claim.
func TestFixtureTransportSmoke(t *testing.T) {
	tmp := t.TempDir()
	fake := `#!/bin/sh
[ "$1" = compose ] && [ "$2" = -p ] && [ "$3" = rgb-rc4-live-smoke ] &&
[ "$5" = tests/compose.yaml ] && [ "$9" = blits ] && [ "${10}" = bitcoind_1 ] &&
[ "${11}" = bitcoin-cli ] && [ "${12}" = -regtest ] || exit 99
case "${13}" in
  getblockhash) printf 'abc123\n' ;;
  gettxout) : ;;
  getrawtransaction) printf '{"hex":"0123","confirmations":9,"blockhash":"a"}\n' ;;
  -rpcwallet=miner) [ "${14}" = signrawtransactionwithwallet ] && printf '{"complete":true}\n' ;;
  *) exit 98 ;;
esac
`
	if err := os.WriteFile(filepath.Join(tmp, "docker"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tmp+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("COMPOSE_PROJECT_NAME", "unrelated")
	var text string
	if rpc("getblockhash", &text, 0) == nil {
		t.Fatal("foreign Compose project not rejected")
	}
	t.Setenv("COMPOSE_PROJECT_NAME", "rgb-rc4-live-smoke")
	if err := rpc("getblockhash", &text, 0); err != nil || text != "abc123" {
		t.Fatalf("plain string: %q %v", text, err)
	}
	var out *txout
	if err := rpc("gettxout", &out, "abc123", 0, true); err != nil || out != nil {
		t.Fatalf("null outpoint: %+v %v", out, err)
	}
	var tx rawtx
	if err := rpc("getrawtransaction", &tx, "abc123", true); err != nil || tx.Hex != "0123" || tx.Confirmations != 9 {
		t.Fatalf("object: %+v %v", tx, err)
	}
	var signed struct{ Complete bool }
	if err := rpcWallet("miner", "signrawtransactionwithwallet", &signed, "abc123"); err != nil || !signed.Complete {
		t.Fatalf("fixture miner: %+v %v", signed, err)
	}
}
