package rbhtrade

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

type v3QuoteExactInputSingleABI struct {
	TokenIn           common.Address `abi:"tokenIn"`
	TokenOut          common.Address `abi:"tokenOut"`
	AmountIn          *big.Int       `abi:"amountIn"`
	Fee               *big.Int       `abi:"fee"`
	SqrtPriceLimitX96 *big.Int       `abi:"sqrtPriceLimitX96"`
}

var (
	varoLaunchInfoSelector          = [4]byte{0x40, 0xe9, 0xab, 0xcc}
	virtualsAntiSniperTypeSelector  = [4]byte{0x3a, 0xa0, 0x12, 0xb4}
	virtualsTaxStartTimeSelector    = [4]byte{0x70, 0xe6, 0xe1, 0x82}
	virtualsStartTimeSelector       = [4]byte{0x78, 0xe9, 0x79, 0x25}
	flapBuyTaxRateSelector          = [4]byte{0x69, 0x1f, 0x22, 0x4f}
	flapSellTaxRateSelector         = [4]byte{0x24, 0x02, 0x4e, 0xfd}
	standardMinimalProxyRuntimeHead = []byte{0x36, 0x3d, 0x3d, 0x37, 0x3d, 0x3d, 0x3d, 0x36, 0x3d, 0x73}
	standardMinimalProxyRuntimeTail = []byte{0x5a, 0xf4, 0x3d, 0x82, 0x80, 0x3e, 0x90, 0x3d, 0x91, 0x60, 0x2b, 0x57, 0xfd, 0x5b, 0xf3}
)

type VaroTokenFee struct {
	Token          common.Address
	Venue          common.Address
	Quote          common.Address
	ProtocolFeeBPS uint32
}

type FlapTokenTax struct {
	BuyTaxBPS  uint32
	SellTaxBPS uint32
}

type VirtualsTokenTaxSchedule struct {
	AntiSniperTaxType uint8
	TaxStartTime      uint64
}

// BuildVaroTokenFeeCall reads the deployed Launchpad's complete per-token
// launch record. DecodeVaroTokenFee pins the identity fields before accepting
// the protocol fee so a layout change fails closed.
func BuildVaroTokenFeeCall(token common.Address) (Call, error) {
	if err := validateAddress(token, "Varo token"); err != nil {
		return Call{}, err
	}
	data := make([]byte, 4+abiWordSize)
	copy(data[:4], varoLaunchInfoSelector[:])
	putAddressWord(data, 4, token)
	return Call{To: defaultAddresses.VaroLaunchpad, Data: data, Value: new(big.Int)}, nil
}

func DecodeVaroTokenFee(data []byte, expectedToken, expectedVenue, expectedQuote common.Address) (VaroTokenFee, error) {
	const wordCount = 13
	if len(data) != wordCount*abiWordSize {
		return VaroTokenFee{}, fmt.Errorf("Varo launch record response length %d", len(data))
	}
	token, err := decodeAddressWord(data, 0)
	if err != nil {
		return VaroTokenFee{}, fmt.Errorf("decode Varo token: %w", err)
	}
	venue, err := decodeAddressWord(data, 3)
	if err != nil {
		return VaroTokenFee{}, fmt.Errorf("decode Varo venue: %w", err)
	}
	quote, err := decodeAddressWord(data, 10)
	if err != nil {
		return VaroTokenFee{}, fmt.Errorf("decode Varo quote: %w", err)
	}
	if token == (common.Address{}) || venue == (common.Address{}) || quote == (common.Address{}) ||
		token != expectedToken || expectedVenue != (common.Address{}) && venue != expectedVenue ||
		expectedQuote != (common.Address{}) && quote != expectedQuote {
		return VaroTokenFee{}, errors.New("Varo launch record identity mismatch")
	}
	fee, err := decodeUint64Word(data, 9)
	if err != nil || fee > 3_000 {
		return VaroTokenFee{}, errors.New("invalid Varo protocol fee")
	}
	return VaroTokenFee{Token: token, Venue: venue, Quote: quote, ProtocolFeeBPS: uint32(fee)}, nil
}

func BuildFlapTokenTaxCalls(token common.Address) ([2]Call, error) {
	if err := validateAddress(token, "Flap token"); err != nil {
		return [2]Call{}, err
	}
	return [2]Call{
		{To: token, Data: append([]byte(nil), flapBuyTaxRateSelector[:]...), Value: new(big.Int)},
		{To: token, Data: append([]byte(nil), flapSellTaxRateSelector[:]...), Value: new(big.Int)},
	}, nil
}

func DecodeFlapTokenTax(results [2][]byte) (FlapTokenTax, error) {
	buy, err := decodeSingleUint64(results[0])
	if err != nil {
		return FlapTokenTax{}, fmt.Errorf("decode Flap buy tax: %w", err)
	}
	sell, err := decodeSingleUint64(results[1])
	if err != nil {
		return FlapTokenTax{}, fmt.Errorf("decode Flap sell tax: %w", err)
	}
	if buy > uint64(protocolFeeBPSBase) || sell > uint64(protocolFeeBPSBase) {
		return FlapTokenTax{}, ErrInvalidBPS
	}
	return FlapTokenTax{BuyTaxBPS: uint32(buy), SellTaxBPS: uint32(sell)}, nil
}

// BuildVirtualsTokenTaxCalls returns tokenAntiSniperType(token),
// pair.taxStartTime(), and pair.startTime(). The last value is the deployed
// router's documented fallback for legacy pairs without a tax start time.
func BuildVirtualsTokenTaxCalls(token, venue common.Address) ([3]Call, error) {
	if err := validateAddress(token, "Virtuals token"); err != nil {
		return [3]Call{}, err
	}
	if err := validateAddress(venue, "Virtuals venue"); err != nil {
		return [3]Call{}, err
	}
	antiData := make([]byte, 4+abiWordSize)
	copy(antiData[:4], virtualsAntiSniperTypeSelector[:])
	putAddressWord(antiData, 4, token)
	return [3]Call{
		{To: defaultAddresses.VirtualsLaunchpad, Data: antiData, Value: new(big.Int)},
		{To: venue, Data: append([]byte(nil), virtualsTaxStartTimeSelector[:]...), Value: new(big.Int)},
		{To: venue, Data: append([]byte(nil), virtualsStartTimeSelector[:]...), Value: new(big.Int)},
	}, nil
}

func DecodeVirtualsTokenTaxSchedule(results [3][]byte) (VirtualsTokenTaxSchedule, error) {
	anti, err := decodeSingleUint64(results[0])
	if err != nil || anti > 5 {
		return VirtualsTokenTaxSchedule{}, errors.New("invalid Virtuals anti-sniper tax type")
	}
	taxStart := uint64(0)
	if len(results[1]) != 0 {
		var err error
		taxStart, err = decodeSingleUint64(results[1])
		if err != nil {
			return VirtualsTokenTaxSchedule{}, fmt.Errorf("decode Virtuals tax start time: %w", err)
		}
	}
	if taxStart == 0 {
		start, err := decodeSingleUint64(results[2])
		if err != nil {
			return VirtualsTokenTaxSchedule{}, errors.New("Virtuals start time fallback is unavailable")
		}
		taxStart = start
	}
	return VirtualsTokenTaxSchedule{AntiSniperTaxType: uint8(anti), TaxStartTime: taxStart}, nil
}

func DecodeStandardMinimalProxyImplementation(runtime []byte) (common.Address, error) {
	if len(runtime) != len(standardMinimalProxyRuntimeHead)+common.AddressLength+len(standardMinimalProxyRuntimeTail) ||
		!bytes.Equal(runtime[:len(standardMinimalProxyRuntimeHead)], standardMinimalProxyRuntimeHead) ||
		!bytes.Equal(runtime[len(runtime)-len(standardMinimalProxyRuntimeTail):], standardMinimalProxyRuntimeTail) {
		return common.Address{}, errors.New("runtime is not a standard EIP-1167 minimal proxy")
	}
	start := len(standardMinimalProxyRuntimeHead)
	implementation := common.BytesToAddress(runtime[start : start+common.AddressLength])
	if implementation == (common.Address{}) {
		return common.Address{}, errors.New("minimal proxy has a zero implementation")
	}
	return implementation, nil
}

func decodeSingleUint64(data []byte) (uint64, error) {
	return decodeUint64Word(data, 0)
}

func decodeUint64Word(data []byte, index int) (uint64, error) {
	offset := index * abiWordSize
	if index < 0 || offset > len(data)-abiWordSize {
		return 0, errors.New("missing ABI word")
	}
	value := new(big.Int).SetBytes(data[offset : offset+abiWordSize])
	if !value.IsUint64() {
		return 0, errors.New("ABI uint overflows uint64")
	}
	return value.Uint64(), nil
}

func decodeAddressWord(data []byte, index int) (common.Address, error) {
	offset := index * abiWordSize
	if index < 0 || offset > len(data)-abiWordSize {
		return common.Address{}, errors.New("missing ABI address word")
	}
	for _, value := range data[offset : offset+12] {
		if value != 0 {
			return common.Address{}, errors.New("ABI address has non-zero padding")
		}
	}
	return common.BytesToAddress(data[offset+12 : offset+abiWordSize]), nil
}

func BuildV3QuoteExactInputSingle(req V3QuoteExactInputSingleRequest) (Call, error) {
	if err := validateAddress(req.TokenIn, "V3 quote token in"); err != nil {
		return Call{}, err
	}
	if err := validateAddress(req.TokenOut, "V3 quote token out"); err != nil {
		return Call{}, err
	}
	if req.TokenIn == req.TokenOut {
		return Call{}, ErrSameCurrency
	}
	if req.Fee == 0 || req.Fee > 0xffffff {
		return Call{}, fmt.Errorf("V3 quote fee: %w", ErrInvalidAmount)
	}
	if err := validateUint(req.AmountIn, 256, true, "V3 quote amount in"); err != nil {
		return Call{}, err
	}
	params := v3QuoteExactInputSingleABI{
		TokenIn: req.TokenIn, TokenOut: req.TokenOut, AmountIn: cloneBig(req.AmountIn),
		Fee: new(big.Int).SetUint64(uint64(req.Fee)), SqrtPriceLimitX96: new(big.Int),
	}
	data, err := v3QuoterABI.Pack("quoteExactInputSingle", params)
	if err != nil {
		return Call{}, fmt.Errorf("encode V3 exact-input quote: %w", err)
	}
	return Call{To: defaultAddresses.V3Quoter, Data: data, Value: new(big.Int)}, nil
}

func DecodeV3QuoteExactInputSingle(data []byte) (V3QuoteResult, error) {
	if len(data) != 4*32 {
		return V3QuoteResult{}, fmt.Errorf("V3 quote response length %d", len(data))
	}
	values, err := v3QuoterABI.Methods["quoteExactInputSingle"].Outputs.Unpack(data)
	if err != nil {
		return V3QuoteResult{}, fmt.Errorf("decode V3 exact-input quote: %w", err)
	}
	if len(values) != 4 {
		return V3QuoteResult{}, errors.New("decode V3 exact-input quote: unexpected result count")
	}
	amountOut, ok0 := values[0].(*big.Int)
	sqrtPriceAfter, ok1 := values[1].(*big.Int)
	ticksCrossed, ok2 := values[2].(uint32)
	gasEstimate, ok3 := values[3].(*big.Int)
	if !ok0 || !ok1 || !ok2 || !ok3 || amountOut.Sign() <= 0 || amountOut.BitLen() > 256 ||
		sqrtPriceAfter.Sign() <= 0 || sqrtPriceAfter.BitLen() > 160 || gasEstimate.Sign() < 0 || gasEstimate.BitLen() > 256 {
		return V3QuoteResult{}, errors.New("decode V3 exact-input quote: unexpected result")
	}
	return V3QuoteResult{
		AmountOut: new(big.Int).Set(amountOut), SqrtPriceX96After: new(big.Int).Set(sqrtPriceAfter),
		InitializedTicksCrossed: ticksCrossed, GasEstimate: new(big.Int).Set(gasEstimate),
	}, nil
}

func BuildV3FactoryGetPool(tokenA, tokenB common.Address, fee uint32) (Call, error) {
	if err := validateAddress(tokenA, "V3 token A"); err != nil {
		return Call{}, err
	}
	if err := validateAddress(tokenB, "V3 token B"); err != nil {
		return Call{}, err
	}
	if tokenA == tokenB {
		return Call{}, ErrSameCurrency
	}
	if fee == 0 || fee > 0xffffff {
		return Call{}, fmt.Errorf("V3 fee: %w", ErrInvalidAmount)
	}
	data, err := v3FactoryABI.Pack("getPool", tokenA, tokenB, new(big.Int).SetUint64(uint64(fee)))
	if err != nil {
		return Call{}, fmt.Errorf("encode V3 getPool: %w", err)
	}
	return Call{To: defaultAddresses.V3Factory, Data: data, Value: new(big.Int)}, nil
}

func DecodeV3FactoryGetPool(data []byte) (common.Address, error) {
	values, err := v3FactoryABI.Methods["getPool"].Outputs.Unpack(data)
	if err != nil {
		return common.Address{}, fmt.Errorf("decode V3 getPool: %w", err)
	}
	if len(values) != 1 {
		return common.Address{}, errors.New("decode V3 getPool: unexpected result count")
	}
	pool, ok := values[0].(common.Address)
	if !ok {
		return common.Address{}, errors.New("decode V3 getPool: unexpected result")
	}
	return pool, nil
}

func BuildV3PoolLiquidity(pool common.Address) (Call, error) {
	if err := validateAddress(pool, "V3 pool"); err != nil {
		return Call{}, err
	}
	data, err := v3PoolABI.Pack("liquidity")
	if err != nil {
		return Call{}, fmt.Errorf("encode V3 liquidity: %w", err)
	}
	return Call{To: pool, Data: data, Value: new(big.Int)}, nil
}

func DecodeV3PoolLiquidity(data []byte) (*big.Int, error) {
	values, err := v3PoolABI.Methods["liquidity"].Outputs.Unpack(data)
	if err != nil {
		return nil, fmt.Errorf("decode V3 liquidity: %w", err)
	}
	if len(values) != 1 {
		return nil, errors.New("decode V3 liquidity: unexpected result count")
	}
	liquidity, ok := values[0].(*big.Int)
	if !ok || liquidity.Sign() < 0 || liquidity.BitLen() > 128 {
		return nil, errors.New("decode V3 liquidity: unexpected result")
	}
	return new(big.Int).Set(liquidity), nil
}

type quoteExactSingleABI struct {
	PoolKey     poolKeyABI `abi:"poolKey"`
	ZeroForOne  bool       `abi:"zeroForOne"`
	ExactAmount *big.Int   `abi:"exactAmount"`
	HookData    []byte     `abi:"hookData"`
}

type O1HookPoolConfig struct {
	Initialized         bool
	TokenIsCurrency0    bool
	CurrentCreator      common.Address
	CreatorFeeRecipient common.Address
	FeeSchedule         O1HookFeeSchedule
}

// BuildO1FactoryFeeConfigCalls returns the three immutable-per-launch inputs
// exposed by the factory. These are startup/cold-path reads; live changes are
// delivered by FeeConfigurationUpdated and pending Feed calldata.
func BuildO1FactoryFeeConfigCalls() ([3]Call, error) {
	var calls [3]Call
	for index, method := range [...]string{"baseFeeBps", "antiSnipeStartTotalBps", "antiSnipeWindowSeconds"} {
		data, err := o1FactoryFeeReadABI.Pack(method)
		if err != nil {
			return [3]Call{}, fmt.Errorf("encode o1 factory %s: %w", method, err)
		}
		calls[index] = Call{To: defaultAddresses.O1Factory, Data: data, Value: new(big.Int)}
	}
	return calls, nil
}

func DecodeO1FactoryFeeConfig(results [3][]byte) (O1HookFeeSchedule, error) {
	values := make([]uint64, len(results))
	methods := [...]string{"baseFeeBps", "antiSnipeStartTotalBps", "antiSnipeWindowSeconds"}
	for index, method := range methods {
		decoded, err := o1FactoryFeeReadABI.Methods[method].Outputs.Unpack(results[index])
		if err != nil {
			return O1HookFeeSchedule{}, fmt.Errorf("decode o1 factory %s: %w", method, err)
		}
		if len(decoded) != 1 {
			return O1HookFeeSchedule{}, fmt.Errorf("decode o1 factory %s: unexpected result count", method)
		}
		switch value := decoded[0].(type) {
		case uint16:
			values[index] = uint64(value)
		case uint32:
			values[index] = uint64(value)
		default:
			return O1HookFeeSchedule{}, fmt.Errorf("decode o1 factory %s: unexpected result", method)
		}
	}
	schedule := O1HookFeeSchedule{
		BaseFeeBPS: uint16(values[0]), AntiSnipeStartTotalBPS: uint16(values[1]),
		AntiSnipeWindowSeconds: uint32(values[2]), LaunchTime: 1,
	}
	if _, err := O1HookFeeBPS(schedule, 1); err != nil {
		return O1HookFeeSchedule{}, err
	}
	schedule.LaunchTime = 0
	return schedule, nil
}

func BuildV4QuoteExactInputSingle(req QuoteExactInputRequest) (Call, error) {
	if len(req.HookData) > MaxHookDataBytes {
		return Call{}, fmt.Errorf("hook data exceeds %d bytes", MaxHookDataBytes)
	}
	if err := validatePoolKey(req.PoolKey); err != nil {
		return Call{}, err
	}
	if err := validateUint(req.AmountIn, 128, true, "quote amount in"); err != nil {
		return Call{}, err
	}
	zeroForOne := false
	switch req.CurrencyIn {
	case req.PoolKey.Currency0:
		zeroForOne = true
	case req.PoolKey.Currency1:
	default:
		return Call{}, ErrCurrencyNotInPool
	}
	data, err := v4QuoterABI.Pack("quoteExactInputSingle", quoteExactSingleABI{PoolKey: toPoolKeyABI(req.PoolKey), ZeroForOne: zeroForOne, ExactAmount: cloneBig(req.AmountIn), HookData: append([]byte(nil), req.HookData...)})
	if err != nil {
		return Call{}, fmt.Errorf("encode v4 quote: %w", err)
	}
	return Call{To: defaultAddresses.V4Quoter, Data: data, Value: new(big.Int)}, nil
}

func DecodeV4QuoteExactInputSingle(data []byte) (QuoteResult, error) {
	if len(data) != 64 {
		return QuoteResult{}, fmt.Errorf("quote response length %d", len(data))
	}
	values, err := v4QuoterABI.Methods["quoteExactInputSingle"].Outputs.Unpack(data)
	if err != nil {
		return QuoteResult{}, fmt.Errorf("decode v4 quote response: %w", err)
	}
	if len(values) != 2 {
		return QuoteResult{}, fmt.Errorf("unexpected v4 quote response field count %d", len(values))
	}
	amountOut, ok0 := values[0].(*big.Int)
	gasEstimate, ok1 := values[1].(*big.Int)
	if !ok0 || !ok1 {
		return QuoteResult{}, fmt.Errorf("unexpected v4 quote response types")
	}
	return QuoteResult{AmountOut: new(big.Int).Set(amountOut), GasEstimate: new(big.Int).Set(gasEstimate)}, nil
}

func BuildStateViewGetSlot0(poolID common.Hash) (Call, error) {
	if poolID == (common.Hash{}) {
		return Call{}, fmt.Errorf("zero pool id")
	}
	data, err := stateViewABI.Pack("getSlot0", poolID)
	if err != nil {
		return Call{}, fmt.Errorf("encode StateView getSlot0: %w", err)
	}
	return Call{To: defaultAddresses.StateView, Data: data, Value: new(big.Int)}, nil
}

func DecodeStateViewSlot0(data []byte) (Slot0, error) {
	if len(data) != 128 {
		return Slot0{}, fmt.Errorf("slot0 response length %d", len(data))
	}
	values, err := stateViewABI.Methods["getSlot0"].Outputs.Unpack(data)
	if err != nil {
		return Slot0{}, fmt.Errorf("decode StateView slot0: %w", err)
	}
	if len(values) != 4 {
		return Slot0{}, fmt.Errorf("unexpected StateView slot0 field count %d", len(values))
	}
	sqrtPrice, ok0 := values[0].(*big.Int)
	tick, ok1 := values[1].(*big.Int)
	protocolFee, ok2 := values[2].(*big.Int)
	lpFee, ok3 := values[3].(*big.Int)
	if !ok0 || !ok1 || !ok2 || !ok3 || !tick.IsInt64() || tick.Int64() < -8388608 || tick.Int64() > 8388607 || protocolFee.Sign() < 0 || protocolFee.BitLen() > 24 || lpFee.Sign() < 0 || lpFee.BitLen() > 24 {
		return Slot0{}, fmt.Errorf("unexpected StateView slot0 response types")
	}
	// #nosec G115 -- ABI values are range-checked as int24/uint24 immediately above.
	return Slot0{SqrtPriceX96: new(big.Int).Set(sqrtPrice), Tick: int32(tick.Int64()), ProtocolFee: uint32(protocolFee.Uint64()), LPFee: uint32(lpFee.Uint64())}, nil
}

func BuildO1HookPoolConfig(poolID common.Hash) (Call, error) {
	if poolID == (common.Hash{}) {
		return Call{}, fmt.Errorf("zero pool id")
	}
	data, err := o1HookReadABI.Pack("poolConfig", poolID)
	if err != nil {
		return Call{}, fmt.Errorf("encode o1 poolConfig: %w", err)
	}
	return Call{To: defaultAddresses.O1Hook, Data: data, Value: new(big.Int)}, nil
}

func DecodeO1HookPoolConfig(data []byte) (O1HookPoolConfig, error) {
	if len(data) != 256 {
		return O1HookPoolConfig{}, fmt.Errorf("o1 poolConfig response length %d", len(data))
	}
	values, err := o1HookReadABI.Methods["poolConfig"].Outputs.Unpack(data)
	if err != nil {
		return O1HookPoolConfig{}, fmt.Errorf("decode o1 poolConfig response: %w", err)
	}
	if len(values) != 8 {
		return O1HookPoolConfig{}, fmt.Errorf("unexpected o1 poolConfig field count %d", len(values))
	}
	initialized, ok0 := values[0].(bool)
	tokenIsCurrency0, ok1 := values[1].(bool)
	currentCreator, ok2 := values[2].(common.Address)
	creatorFeeRecipient, ok3 := values[3].(common.Address)
	baseFee, ok4 := values[4].(uint16)
	antiSnipeStart, ok5 := values[5].(uint16)
	antiSnipeWindow, ok6 := values[6].(uint32)
	launchTime, ok7 := values[7].(*big.Int)
	if !ok0 || !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 || !launchTime.IsUint64() || launchTime.BitLen() > 48 {
		return O1HookPoolConfig{}, fmt.Errorf("unexpected o1 poolConfig response types")
	}
	config := O1HookPoolConfig{
		Initialized: initialized, TokenIsCurrency0: tokenIsCurrency0,
		CurrentCreator: currentCreator, CreatorFeeRecipient: creatorFeeRecipient,
		FeeSchedule: O1HookFeeSchedule{BaseFeeBPS: baseFee, AntiSnipeStartTotalBPS: antiSnipeStart, AntiSnipeWindowSeconds: antiSnipeWindow, LaunchTime: launchTime.Uint64()},
	}
	if !config.Initialized || config.CurrentCreator == (common.Address{}) || config.CreatorFeeRecipient == (common.Address{}) {
		return O1HookPoolConfig{}, ErrInvalidO1HookState
	}
	if _, err := O1HookFeeBPS(config.FeeSchedule, config.FeeSchedule.LaunchTime); err != nil {
		return O1HookPoolConfig{}, err
	}
	return config, nil
}
