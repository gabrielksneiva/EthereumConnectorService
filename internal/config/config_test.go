package config

import (
	"os"
	"testing"
)

func TestLoadFromEnv_ParsesJSON(t *testing.T) {
	t.Parallel()
	prev := os.Getenv("EVM_RPC_MAP")
	defer os.Setenv("EVM_RPC_MAP", prev)

	_ = os.Setenv("EVM_RPC_MAP", `{"ETH":"https://eth.test","POLYGON":"https://polygon.test"}`)
	c := LoadFromEnv()
	if len(c.ChainRPC) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(c.ChainRPC))
	}
	if c.ChainRPC["ETH"] != "https://eth.test" {
		t.Fatalf("unexpected ETH url: %s", c.ChainRPC["ETH"])
	}
}
