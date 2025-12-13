package ethereum_rpc

import (
	"math/big"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHexHelpers(t *testing.T) {
	// hexToBigInt
	bi, err := hexToBigInt("0x0")
	require.NoError(t, err)
	require.Equal(t, int64(0), bi.Int64())

	bi2, err := hexToBigInt("0x0a")
	require.NoError(t, err)
	require.Equal(t, int64(10), bi2.Int64())

	// hexToUint64
	u, err := hexToUint64("0x0")
	require.NoError(t, err)
	require.Equal(t, uint64(0), u)

	u2, err := hexToUint64("0x10")
	require.NoError(t, err)
	require.Equal(t, uint64(16), u2)

	// hexToBytes
	b, err := hexToBytes("0x0102")
	require.NoError(t, err)
	require.Equal(t, []byte{1, 2}, b)

	// big int edge: empty
	bi3, err := hexToBigInt("")
	require.NoError(t, err)
	require.Equal(t, int64(0), bi3.Int64())

	// large number
	large := "0x" + big.NewInt(0).Exp(big.NewInt(2), big.NewInt(64), nil).Text(16)
	_, _ = hexToBigInt(large)
}
