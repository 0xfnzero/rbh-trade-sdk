package rbhtrade

import "math/big"

var (
	flapWAD         = new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	flapTotalSupply = new(big.Int).Mul(big.NewInt(1_000_000_000), new(big.Int).Set(flapWAD))
)

// FlapCurveState is fully recoverable from TokenCurveSetV2,
// TokenDexSupplyThreshSet and FlapTokenCirculatingSupplyChanged logs.
type FlapCurveState struct {
	R                  *big.Int
	H                  *big.Int
	K                  *big.Int
	CirculatingSupply  *big.Int
	DexSupplyThreshold *big.Int
}

func validateFlapCurveState(state FlapCurveState) error {
	if state.R == nil || state.H == nil || state.K == nil || state.CirculatingSupply == nil || state.DexSupplyThreshold == nil || state.R.Sign() <= 0 || state.H.Sign() < 0 || state.K.Sign() <= 0 || state.CirculatingSupply.Sign() < 0 || state.DexSupplyThreshold.Sign() <= 0 || state.CirculatingSupply.Cmp(state.DexSupplyThreshold) > 0 || state.DexSupplyThreshold.Cmp(flapTotalSupply) > 0 {
		return ErrInvalidTransaction
	}
	return nil
}

func flapDivWadUp(x, y *big.Int) (*big.Int, error) {
	if x == nil || y == nil || x.Sign() < 0 || y.Sign() <= 0 {
		return nil, ErrInvalidTransaction
	}
	numerator := new(big.Int).Mul(x, flapWAD)
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(numerator, y, remainder)
	if remainder.Sign() != 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	return quotient, nil
}

func flapEstimateReserve(state FlapCurveState, supply *big.Int) (*big.Int, error) {
	denominator := new(big.Int).Add(flapTotalSupply, state.H)
	denominator.Sub(denominator, supply)
	value, err := flapDivWadUp(state.K, denominator)
	if err != nil || value.Cmp(state.R) < 0 {
		return nil, ErrInvalidTransaction
	}
	return value.Sub(value, state.R), nil
}

func flapEstimateSupply(state FlapCurveState, reserve *big.Int) (*big.Int, error) {
	denominator := new(big.Int).Add(state.R, reserve)
	value, err := flapDivWadUp(state.K, denominator)
	if err != nil {
		return nil, err
	}
	supply := new(big.Int).Add(flapTotalSupply, state.H)
	if supply.Cmp(value) < 0 {
		return nil, ErrInvalidTransaction
	}
	return supply.Sub(supply, value), nil
}

func QuoteFlapCurveBuy(state FlapCurveState, amountIn *big.Int, totalFeeBPS uint32) (*big.Int, error) {
	if err := validateFlapCurveState(state); err != nil || amountIn == nil || amountIn.Sign() <= 0 || totalFeeBPS >= protocolFeeBPSBase {
		return nil, ErrInvalidTransaction
	}
	currentReserve, err := flapEstimateReserve(state, state.CirculatingSupply)
	if err != nil {
		return nil, err
	}
	maxReserve, err := flapEstimateReserve(state, state.DexSupplyThreshold)
	if err != nil || maxReserve.Cmp(currentReserve) < 0 {
		return nil, ErrInvalidTransaction
	}
	effective := new(big.Int).Mul(amountIn, new(big.Int).SetUint64(uint64(protocolFeeBPSBase-totalFeeBPS)))
	effective.Div(effective, new(big.Int).SetUint64(uint64(protocolFeeBPSBase)))
	remaining := new(big.Int).Sub(maxReserve, currentReserve)
	if effective.Cmp(remaining) > 0 {
		effective.Set(remaining)
	}
	newSupply, err := flapEstimateSupply(state, new(big.Int).Add(currentReserve, effective))
	if err != nil || newSupply.Cmp(state.CirculatingSupply) <= 0 {
		return nil, ErrInvalidTransaction
	}
	return newSupply.Sub(newSupply, state.CirculatingSupply), nil
}

func QuoteFlapCurveSell(state FlapCurveState, amountIn *big.Int, totalFeeBPS uint32) (*big.Int, error) {
	if err := validateFlapCurveState(state); err != nil || amountIn == nil || amountIn.Sign() <= 0 || amountIn.Cmp(state.CirculatingSupply) > 0 || totalFeeBPS >= protocolFeeBPSBase {
		return nil, ErrInvalidTransaction
	}
	currentReserve, err := flapEstimateReserve(state, state.CirculatingSupply)
	if err != nil {
		return nil, err
	}
	newSupply := new(big.Int).Sub(state.CirculatingSupply, amountIn)
	newReserve, err := flapEstimateReserve(state, newSupply)
	if err != nil || currentReserve.Cmp(newReserve) <= 0 {
		return nil, ErrInvalidTransaction
	}
	output := new(big.Int).Sub(currentReserve, newReserve)
	output.Mul(output, new(big.Int).SetUint64(uint64(protocolFeeBPSBase-totalFeeBPS)))
	output.Div(output, new(big.Int).SetUint64(uint64(protocolFeeBPSBase)))
	if output.Sign() <= 0 {
		return nil, ErrInvalidTransaction
	}
	return output, nil
}

func VirtualsAntiSniperBuyFeeBPS(startBPS uint32, taxType uint8, launchTime, timestamp uint64) (uint32, error) {
	return virtualsAntiSniperFeeBPS(startBPS, taxType, launchTime, timestamp, taxType == 1 || taxType == 2 || taxType == 4 || taxType == 5)
}

func VirtualsAntiSniperSellFeeBPS(startBPS uint32, taxType uint8, launchTime, timestamp uint64) (uint32, error) {
	return virtualsAntiSniperFeeBPS(startBPS, taxType, launchTime, timestamp, taxType == 3 || taxType == 4)
}

func virtualsAntiSniperFeeBPS(startBPS uint32, taxType uint8, launchTime, timestamp uint64, applies bool) (uint32, error) {
	if startBPS > 9_900 || startBPS%100 != 0 || taxType > 5 {
		return 0, ErrInvalidBPS
	}
	if !applies {
		return 0, nil
	}
	if launchTime == 0 || timestamp == 0 {
		return 0, ErrInvalidBPS
	}
	var duration uint64
	switch taxType {
	case 1:
		duration = 60
	case 2, 3, 4:
		duration = 5_880
	case 5:
		duration = 600
	}
	if timestamp < launchTime {
		return startBPS, nil
	}
	elapsed := timestamp - launchTime
	if elapsed >= duration {
		return 0, nil
	}
	// FRouterV3 stores tax as an integer percentage and truncates before it
	// calculates the token amount. Preserve that whole-percent rounding here.
	percent := uint64(startBPS/100) * (duration - elapsed) / duration
	return uint32(percent * 100), nil
}

// V2Reserves is an ordered constant-product reserve pair. ReserveIn and
// ReserveOut must match the requested swap direction.
type V2Reserves struct {
	ReserveIn  *big.Int
	ReserveOut *big.Int
}

// QuoteV2ExactInput matches Uniswap V2 getAmountOut. feeBPS is charged from
// the input before applying x*y=k.
func QuoteV2ExactInput(reserves V2Reserves, amountIn *big.Int, feeBPS uint32) (*big.Int, error) {
	if reserves.ReserveIn == nil || reserves.ReserveOut == nil || amountIn == nil ||
		reserves.ReserveIn.Sign() <= 0 || reserves.ReserveOut.Sign() <= 0 || amountIn.Sign() <= 0 || feeBPS >= protocolFeeBPSBase {
		return nil, ErrInvalidTransaction
	}
	feeMultiplier := new(big.Int).SetUint64(uint64(protocolFeeBPSBase - feeBPS))
	amountWithFee := new(big.Int).Mul(amountIn, feeMultiplier)
	numerator := new(big.Int).Mul(amountWithFee, reserves.ReserveOut)
	denominator := new(big.Int).Mul(reserves.ReserveIn, new(big.Int).SetUint64(uint64(protocolFeeBPSBase)))
	denominator.Add(denominator, amountWithFee)
	if denominator.Sign() <= 0 {
		return nil, ErrInvalidTransaction
	}
	output := numerator.Div(numerator, denominator)
	if output.Sign() <= 0 || output.Cmp(reserves.ReserveOut) >= 0 {
		return nil, ErrInvalidTransaction
	}
	return output, nil
}

func applyTransferTax(amount *big.Int, taxBPS uint32) (*big.Int, error) {
	if amount == nil || amount.Sign() <= 0 || taxBPS >= protocolFeeBPSBase {
		return nil, ErrInvalidTransaction
	}
	tax := new(big.Int).Mul(amount, new(big.Int).SetUint64(uint64(taxBPS)))
	tax.Div(tax, new(big.Int).SetUint64(uint64(protocolFeeBPSBase)))
	net := new(big.Int).Sub(new(big.Int).Set(amount), tax)
	if net.Sign() <= 0 {
		return nil, ErrInvalidTransaction
	}
	return net, nil
}

// QuoteFlapGraduatedV2Buy applies the V2 LP fee to native input and the token's
// buy tax to the pair's gross token output, matching Tax Token V3 settlement.
func QuoteFlapGraduatedV2Buy(reserves V2Reserves, nativeIn *big.Int, buyTaxBPS uint32) (*big.Int, error) {
	gross, err := QuoteV2ExactInput(reserves, nativeIn, FlapGraduatedV2FeeBPS)
	if err != nil {
		return nil, err
	}
	return applyTransferTax(gross, buyTaxBPS)
}

// QuoteFlapGraduatedV2Sell applies token tax before the amount reaches the pair,
// then prices the net token input with the canonical V2 LP fee.
func QuoteFlapGraduatedV2Sell(reserves V2Reserves, tokenIn *big.Int, sellTaxBPS uint32) (*big.Int, error) {
	effective, err := applyTransferTax(tokenIn, sellTaxBPS)
	if err != nil {
		return nil, err
	}
	return QuoteV2ExactInput(reserves, effective, FlapGraduatedV2FeeBPS)
}

// VirtualsBondingState follows FPairV2 tokenA/tokenB ordering: token reserve
// first and VIRTUAL reserve second. FRouterV3 has no additional LP fee; it
// removes the normal and anti-sniper taxes before applying the invariant.
type VirtualsBondingState struct {
	TokenReserve   *big.Int
	VirtualReserve *big.Int
	K              *big.Int
}

func QuoteVirtualsBondingBuy(state VirtualsBondingState, virtualIn *big.Int, normalTaxBPS, antiSniperTaxBPS uint32) (*big.Int, error) {
	if state.TokenReserve == nil || state.VirtualReserve == nil || state.K == nil || virtualIn == nil ||
		state.TokenReserve.Sign() <= 0 || state.VirtualReserve.Sign() <= 0 || state.K.Sign() <= 0 || virtualIn.Sign() <= 0 {
		return nil, ErrInvalidTransaction
	}
	totalTax := uint64(normalTaxBPS) + uint64(antiSniperTaxBPS)
	if totalTax >= uint64(protocolFeeBPSBase) {
		return nil, ErrInvalidBPS
	}
	// FRouterV3 rounds the normal and anti-sniper deductions independently.
	normalFee := new(big.Int).Mul(virtualIn, new(big.Int).SetUint64(uint64(normalTaxBPS)))
	normalFee.Div(normalFee, new(big.Int).SetUint64(uint64(protocolFeeBPSBase)))
	antiSniperFee := new(big.Int).Mul(virtualIn, new(big.Int).SetUint64(uint64(antiSniperTaxBPS)))
	antiSniperFee.Div(antiSniperFee, new(big.Int).SetUint64(uint64(protocolFeeBPSBase)))
	effective := new(big.Int).Sub(new(big.Int).Set(virtualIn), normalFee)
	effective.Sub(effective, antiSniperFee)
	if effective.Sign() <= 0 {
		return nil, ErrInvalidTransaction
	}
	newVirtualReserve := new(big.Int).Add(state.VirtualReserve, effective)
	newTokenReserve := new(big.Int).Div(new(big.Int).Set(state.K), newVirtualReserve)
	if newTokenReserve.Sign() < 0 || newTokenReserve.Cmp(state.TokenReserve) >= 0 {
		return nil, ErrInvalidTransaction
	}
	output := new(big.Int).Sub(state.TokenReserve, newTokenReserve)
	if output.Sign() <= 0 || output.Cmp(state.TokenReserve) > 0 {
		return nil, ErrInvalidTransaction
	}
	return output, nil
}

// QuoteVirtualsBondingSell matches FRouterV3.sell: the invariant prices the
// full token input first, then normal and anti-sniper taxes are rounded and
// deducted independently from the gross VIRTUAL output.
func QuoteVirtualsBondingSell(state VirtualsBondingState, tokenIn *big.Int, normalTaxBPS, antiSniperTaxBPS uint32) (*big.Int, error) {
	if state.TokenReserve == nil || state.VirtualReserve == nil || state.K == nil || tokenIn == nil ||
		state.TokenReserve.Sign() <= 0 || state.VirtualReserve.Sign() <= 0 || state.K.Sign() <= 0 || tokenIn.Sign() <= 0 ||
		normalTaxBPS > 9_900 || normalTaxBPS%100 != 0 || antiSniperTaxBPS%100 != 0 {
		return nil, ErrInvalidTransaction
	}
	if uint64(normalTaxBPS)+uint64(antiSniperTaxBPS) > 9_900 {
		antiSniperTaxBPS = 9_900 - normalTaxBPS
	}
	newTokenReserve := new(big.Int).Add(state.TokenReserve, tokenIn)
	newVirtualReserve := new(big.Int).Div(new(big.Int).Set(state.K), newTokenReserve)
	if newVirtualReserve.Sign() < 0 || newVirtualReserve.Cmp(state.VirtualReserve) >= 0 {
		return nil, ErrInvalidTransaction
	}
	gross := new(big.Int).Sub(state.VirtualReserve, newVirtualReserve)
	normalFee := new(big.Int).Mul(gross, new(big.Int).SetUint64(uint64(normalTaxBPS)))
	normalFee.Div(normalFee, new(big.Int).SetUint64(uint64(protocolFeeBPSBase)))
	antiSniperFee := new(big.Int).Mul(gross, new(big.Int).SetUint64(uint64(antiSniperTaxBPS)))
	antiSniperFee.Div(antiSniperFee, new(big.Int).SetUint64(uint64(protocolFeeBPSBase)))
	output := new(big.Int).Sub(gross, normalFee)
	output.Sub(output, antiSniperFee)
	if output.Sign() <= 0 {
		return nil, ErrInvalidTransaction
	}
	return output, nil
}

// QuoteVirtualsNativeBuy prices the deployed native router's two-hop path:
// WETH -> VIRTUAL through the fixed Uniswap V2 pair, then VIRTUAL -> token
// through FPairV2. It returns both amounts so both router slippage guards can
// be populated without an RPC quote.
func QuoteVirtualsNativeBuy(nativePair V2Reserves, bonding VirtualsBondingState, nativeIn *big.Int, normalTaxBPS, antiSniperTaxBPS uint32) (*big.Int, *big.Int, error) {
	virtualOut, err := QuoteV2ExactInput(nativePair, nativeIn, VirtualsV2PoolFeeBPS)
	if err != nil {
		return nil, nil, err
	}
	tokenOut, err := QuoteVirtualsBondingBuy(bonding, virtualOut, normalTaxBPS, antiSniperTaxBPS)
	if err != nil {
		return nil, nil, err
	}
	return virtualOut, tokenOut, nil
}

// QuoteVirtualsNativeSell prices token -> VIRTUAL through FPairV2 and then
// VIRTUAL -> WETH through the fixed Uniswap V2 pair.
func QuoteVirtualsNativeSell(bonding VirtualsBondingState, nativePair V2Reserves, tokenIn *big.Int, normalTaxBPS, antiSniperTaxBPS uint32) (*big.Int, *big.Int, error) {
	virtualOut, err := QuoteVirtualsBondingSell(bonding, tokenIn, normalTaxBPS, antiSniperTaxBPS)
	if err != nil {
		return nil, nil, err
	}
	nativeOut, err := QuoteV2ExactInput(nativePair, virtualOut, VirtualsV2PoolFeeBPS)
	if err != nil {
		return nil, nil, err
	}
	return virtualOut, nativeOut, nil
}
