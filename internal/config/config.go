// Code scaffolded by goctl. Safe to edit.
// goctl 1.9.2

package config

import (
	"encoding/json"
	"os"

	"github.com/zeromicro/go-zero/rest"
)

// Config contains application configuration including REST and chain RPC map.
type Config struct {
	rest.RestConf

	// ChainRPC maps logical chain names (e.g. "mainnet", "sepolia") to RPC URLs.
	ChainRPC map[string]string `json:"chain_rpc"`
}

// LoadFromEnv loads chain RPC mapping from environment variable EVM_RPC_MAP (JSON object). If not set or invalid, returns empty map.
func LoadFromEnv() Config {
	c := Config{ChainRPC: map[string]string{}}
	if v := os.Getenv("EVM_RPC_MAP"); v != "" {
		_ = json.Unmarshal([]byte(v), &c.ChainRPC)
	}
	return c
}
