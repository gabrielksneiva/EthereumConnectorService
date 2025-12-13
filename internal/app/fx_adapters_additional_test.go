package app
package app

import (
    "testing"

    "github.com/stretchr/testify/require"
    "github.com/google/uuid"
    eth "internal/adapters/ethereum_rpc"
    pg "internal/adapters/postgres"
    "internal/adapters/wallet"
)

func TestProvideFactories_NoPanic(t *testing.T) {
    // Basic smoke test to call provider helpers and ensure types are created

    // ProvideEthereumRPC: use a noop RPC constructor if available
    noop := eth.NewNoop()
    require.NotNil(t, noop)

    // ProvideWalletSigner: attempt to create a wallet signer using package constructor
    s, err := wallet.New()
    if err == nil {
        require.NotNil(t, s)
        addr := s.Address()
        require.NotEmpty(t, addr)
    }

    // ProvidePostgresRepo: create repo with a nil DB parameter
    repo := pg.NewPostgresRepo(nil)
    require.NotNil(t, repo)

    // Registry basic operations
    r := NewRegistry()
    require.NotNil(t, r)
    if s != nil {
        err = r.RegisterSigner("test", func() (wallet.Signer, error) { return s, nil })
        require.NoError(t, err)
        got, err := r.GetSigner("test")
        require.NoError(t, err)
        require.Equal(t, s, got)
    }

    // sanity-check uuid generation used in some providers
    _ = uuid.New()
}
