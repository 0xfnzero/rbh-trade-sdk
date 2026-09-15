package rbhtrade

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

var ErrInvalidLongHookState = errors.New("invalid Long hook state")

// QuoteLongRehypeV4ExactInput reproduces the Long Doppler initializer's
// dynamic LP fee followed by Rehype's exact-input output fee. The caller must
// obtain both fees from the verified create calldata and Rehype schedule.
func QuoteLongRehypeV4ExactInput(state V4PoolState, currencyIn common.Address, amountIn *big.Int, lpFee, hookFee, hookFeeDenominator uint32) (*big.Int, error) {
	if state.PoolKey.Hooks != defaultAddresses.LongDopplerHook ||
		state.PoolKey.Fee != 1<<23 || lpFee > maxDopplerLPFee ||
		hookFeeDenominator == 0 || hookFee >= hookFeeDenominator ||
		state.HookFeeBPS != 0 || state.CreatorTaxBPS != 0 {
		return nil, ErrInvalidLongHookState
	}
	state.PoolKey.Fee = lpFee
	out, err := QuoteV4ExactInput(state, currencyIn, amountIn)
	if err != nil {
		return nil, err
	}
	fee := new(big.Int).Mul(out, new(big.Int).SetUint64(uint64(hookFee)))
	fee.Div(fee, new(big.Int).SetUint64(uint64(hookFeeDenominator)))
	out.Sub(out, fee)
	if out.Sign() <= 0 {
		return nil, ErrInvalidLongHookState
	}
	return out, nil
}
