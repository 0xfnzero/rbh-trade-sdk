package rbhtrade

import (
	"context"
	"errors"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

func TestRobinhoodDeployment(t *testing.T) {
	rpcURL := os.Getenv("ROBINHOOD_RPC_URL")
	if rpcURL == "" {
		t.Skip("set ROBINHOOD_RPC_URL to run the live deployment check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	backend, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	if _, err := NewClientChecked(ctx, backend); err != nil {
		t.Fatal(err)
	}
}

func TestRobinhoodV3Quoter(t *testing.T) {
	rpcURL := os.Getenv("ROBINHOOD_RPC_URL")
	if rpcURL == "" {
		t.Skip("set ROBINHOOD_RPC_URL to run the live V3 quote check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	backend, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()

	addresses := DefaultAddressBook()
	var quoteErrors []error
	for _, fee := range []uint32{100, 500, 3_000, 10_000} {
		getPool, buildErr := BuildV3FactoryGetPool(addresses.USDG, addresses.WETH, fee)
		if buildErr != nil {
			t.Fatal(buildErr)
		}
		result, callErr := backend.CallContract(ctx, ethereum.CallMsg{To: &getPool.To, Data: getPool.Data}, nil)
		if callErr != nil {
			t.Fatal(callErr)
		}
		pool, decodeErr := DecodeV3FactoryGetPool(result)
		if decodeErr != nil {
			t.Fatal(decodeErr)
		}
		if pool == (addresses.USDG) || pool == (addresses.WETH) {
			t.Fatalf("factory returned token address as pool for fee %d", fee)
		}
		if pool == (common.Address{}) {
			continue
		}
		quoteCall, buildErr := BuildV3QuoteExactInputSingle(V3QuoteExactInputSingleRequest{
			TokenIn: addresses.USDG, TokenOut: addresses.WETH, Fee: fee, AmountIn: big.NewInt(1_000_000),
		})
		if buildErr != nil {
			t.Fatal(buildErr)
		}
		result, callErr = backend.CallContract(ctx, ethereum.CallMsg{To: &quoteCall.To, Data: quoteCall.Data}, nil)
		if callErr != nil {
			quoteErrors = append(quoteErrors, callErr)
			continue
		}
		quoted, decodeErr := DecodeV3QuoteExactInputSingle(result)
		if decodeErr != nil {
			quoteErrors = append(quoteErrors, decodeErr)
			continue
		}
		if quoted.AmountOut.Sign() > 0 && quoted.SqrtPriceX96After.Sign() > 0 {
			return
		}
	}
	t.Fatalf("no executable USDG/WETH V3 quote: %v", errors.Join(quoteErrors...))
}
