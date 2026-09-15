package rbhtrade

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestQuoteLongRehypeV4ExactInputAppliesOutputFee(t *testing.T) {
	token := common.HexToAddress("0x1000000000000000000000000000000000000001")
	state := V4PoolState{
		PoolKey:      PoolKey{Currency0: common.Address{}, Currency1: token, Fee: 1 << 23, TickSpacing: 60, Hooks: DefaultAddressBook().LongDopplerHook},
		SqrtPriceX96: new(big.Int).Lsh(big.NewInt(1), 96), Tick: 0,
		Ranges: []V4LiquidityRange{{TickLower: -887220, TickUpper: 887220, Delta: big.NewInt(1_000_000_000_000)}},
	}
	base := state
	base.PoolKey.Fee = 3_000
	gross, err := QuoteV4ExactInput(base, common.Address{}, big.NewInt(1_000_000))
	if err != nil {
		t.Fatal(err)
	}
	want := new(big.Int).Sub(gross, new(big.Int).Div(new(big.Int).Mul(gross, big.NewInt(200_000)), big.NewInt(1_000_000)))
	got, err := QuoteLongRehypeV4ExactInput(state, common.Address{}, big.NewInt(1_000_000), 3_000, 200_000, 1_000_000)
	if err != nil || got.Cmp(want) != 0 {
		t.Fatalf("quote=%v err=%v want=%v", got, err, want)
	}
}

func TestQuoteLongRehypeV4ExactInputRejectsInvalidMetadata(t *testing.T) {
	state := V4PoolState{PoolKey: PoolKey{Hooks: DefaultAddressBook().LongDopplerHook, Fee: 1 << 23}}
	if _, err := QuoteLongRehypeV4ExactInput(state, common.Address{}, big.NewInt(1), 3_000, 1_000_000, 1_000_000); !errors.Is(err, ErrInvalidLongHookState) {
		t.Fatalf("invalid hook fee error=%v", err)
	}
}
