package rbhtrade

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	CommandV3SwapExactIn    byte = 0x00
	CommandPermit2Transfer  byte = 0x02
	CommandUnwrapWETH       byte = 0x0c
	CommandV4Swap           byte = 0x10
	ActionSwapExactInSingle byte = 0x06
	ActionSettle            byte = 0x0b
	ActionSettleAll         byte = 0x0c
	ActionTake              byte = 0x0e
	ActionTakeAll           byte = 0x0f
)

var (
	actionContractBalance = new(big.Int).Lsh(big.NewInt(1), 255)
	addressSender         = common.BigToAddress(big.NewInt(1))
	addressThis           = common.BigToAddress(big.NewInt(2))
)

func PoolID(key PoolKey) ([32]byte, error) {
	if err := validatePoolKey(key); err != nil {
		return [32]byte{}, err
	}
	var encoded [5 * abiWordSize]byte
	putAddressWord(encoded[:], 0, key.Currency0)
	putAddressWord(encoded[:], abiWordSize, key.Currency1)
	putUint64Word(encoded[:], 2*abiWordSize, uint64(key.Fee))
	putUint64Word(encoded[:], 3*abiWordSize, uint64(key.TickSpacing))
	putAddressWord(encoded[:], 4*abiWordSize, key.Hooks)
	return crypto.Keccak256Hash(encoded[:]), nil
}

// BuildWETHToNativeV4ExactInput uses the router's existing Permit2 approval to
// fund a native-currency V4 swap from WETH without a separate unwrap
// transaction or nonce.
func BuildWETHToNativeV4ExactInput(req WETHToNativeV4ExactInputRequest) (Call, error) {
	if len(req.HookData) > MaxHookDataBytes {
		return Call{}, fmt.Errorf("hook data exceeds %d bytes", MaxHookDataBytes)
	}
	if err := validatePoolKey(req.V4PoolKey); err != nil {
		return Call{}, err
	}
	if err := validateUint(req.AmountIn, 128, true, "amount in"); err != nil {
		return Call{}, err
	}
	if err := validateUint(req.AmountOutMinimum, 128, false, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if req.Deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	if req.CurrencyOut == (common.Address{}) {
		return Call{}, errors.New("WETH-funded V4 output must be ERC-20")
	}
	if req.V4PoolKey.Currency0 != (common.Address{}) && req.V4PoolKey.Currency1 != (common.Address{}) {
		return Call{}, errors.New("WETH-funded V4 pool must contain native currency")
	}
	if req.CurrencyOut != req.V4PoolKey.Currency0 && req.CurrencyOut != req.V4PoolKey.Currency1 {
		return Call{}, ErrCurrencyNotInPool
	}
	zeroForOne := req.V4PoolKey.Currency0 == (common.Address{})
	minV4Price := cloneBig(req.V4MinHopPriceX36)
	if err := validateUint(minV4Price, 256, false, "V4 minimum hop price"); err != nil {
		return Call{}, err
	}

	transfer, err := addressAddressUint160Args.Pack(defaultAddresses.WETH, addressThis, cloneBig(req.AmountIn))
	if err != nil {
		return Call{}, fmt.Errorf("encode Permit2 WETH transfer: %w", err)
	}
	unwrap, err := addressUint256Args.Pack(addressThis, cloneBig(req.AmountIn))
	if err != nil {
		return Call{}, fmt.Errorf("encode WETH unwrap: %w", err)
	}
	v4Input, err := encodeRouterFundedV4Plan(req.V4PoolKey, req.CurrencyOut, req.AmountOutMinimum, minV4Price, req.HookData, zeroForOne)
	if err != nil {
		return Call{}, err
	}
	data, err := universalRouterABI.Pack(
		"execute",
		[]byte{CommandPermit2Transfer, CommandUnwrapWETH, CommandV4Swap},
		[][]byte{transfer, unwrap, v4Input},
		new(big.Int).SetUint64(req.Deadline),
	)
	if err != nil {
		return Call{}, fmt.Errorf("encode WETH-funded universal route: %w", err)
	}
	return Call{To: defaultAddresses.UniversalRouter, Data: data, Value: new(big.Int)}, nil
}

func BuildV4ExactInputSingle(req ExactInputRequest) (Call, error) {
	if len(req.HookData) > MaxHookDataBytes {
		return Call{}, fmt.Errorf("hook data exceeds %d bytes", MaxHookDataBytes)
	}
	if err := validatePoolKey(req.PoolKey); err != nil {
		return Call{}, err
	}
	if req.CurrencyIn == req.CurrencyOut {
		return Call{}, ErrSameCurrency
	}
	if err := validateUint(req.AmountIn, 128, true, "amount in"); err != nil {
		return Call{}, err
	}
	if err := validateUint(req.AmountOutMinimum, 128, false, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if req.Deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}

	zeroForOne := false
	switch {
	case req.CurrencyIn == req.PoolKey.Currency0 && req.CurrencyOut == req.PoolKey.Currency1:
		zeroForOne = true
	case req.CurrencyIn == req.PoolKey.Currency1 && req.CurrencyOut == req.PoolKey.Currency0:
	default:
		return Call{}, ErrCurrencyNotInPool
	}

	minHopPrice := req.MinHopPriceX36
	if minHopPrice == nil {
		minHopPrice = new(big.Int)
	}
	if err := validateUint(minHopPrice, 256, false, "minimum hop price"); err != nil {
		return Call{}, err
	}
	data, err := encodeV4ExactInputSingle(req, zeroForOne, minHopPrice)
	if err != nil {
		return Call{}, err
	}
	value := new(big.Int)
	if req.CurrencyIn == (common.Address{}) {
		value.Set(req.AmountIn)
	}
	return Call{To: defaultAddresses.UniversalRouter, Data: data, Value: value}, nil
}

// BuildV3ToV4ExactInput converts a fixed ERC-20 input through one or more V3
// pools and consumes the entire V3 output in a final V4 pool. The V3 output is
// retained by Universal Router, settled into PoolManager as router-owned
// credit, then consumed via V4 OPEN_DELTA. No intermediate quote is required.
func BuildV3ToV4ExactInput(req V3ToV4ExactInputRequest) (Call, error) {
	if len(req.HookData) > MaxHookDataBytes {
		return Call{}, fmt.Errorf("hook data exceeds %d bytes", MaxHookDataBytes)
	}
	if err := validatePoolKey(req.V4PoolKey); err != nil {
		return Call{}, err
	}
	if len(req.V3Path) == 0 || len(req.V3Path) > MaxDynamicItems {
		return Call{}, errors.New("V3 path must contain at least one hop")
	}
	if err := validateUint(req.AmountIn, 160, true, "amount in"); err != nil {
		return Call{}, err
	}
	if err := validateUint(req.V3AmountOutMinimum, 256, false, "V3 minimum amount out"); err != nil {
		return Call{}, err
	}
	if err := validateUint(req.AmountOutMinimum, 128, false, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if req.Deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	if len(req.V3MinHopPricesX36) != 0 && len(req.V3MinHopPricesX36) != len(req.V3Path) {
		return Call{}, ErrMismatchedLengths
	}
	for index, price := range req.V3MinHopPricesX36 {
		if err := validateUint(price, 256, false, fmt.Sprintf("V3 minimum hop price %d", index)); err != nil {
			return Call{}, err
		}
	}

	path, intermediate, err := encodeV3Path(req.V3Path)
	if err != nil {
		return Call{}, err
	}
	if intermediate != req.V4PoolKey.Currency0 && intermediate != req.V4PoolKey.Currency1 {
		return Call{}, ErrCurrencyNotInPool
	}
	if req.CurrencyOut != req.V4PoolKey.Currency0 && req.CurrencyOut != req.V4PoolKey.Currency1 {
		return Call{}, ErrCurrencyNotInPool
	}
	if intermediate == req.CurrencyOut {
		return Call{}, ErrSameCurrency
	}
	zeroForOne := intermediate == req.V4PoolKey.Currency0
	minV4Price := cloneBig(req.V4MinHopPriceX36)
	if err := validateUint(minV4Price, 256, false, "V4 minimum hop price"); err != nil {
		return Call{}, err
	}

	v3Input, err := v3ExactInputArgs.Pack(addressThis, cloneBig(req.AmountIn), cloneBig(req.V3AmountOutMinimum), path, true, cloneBigSlice(req.V3MinHopPricesX36))
	if err != nil {
		return Call{}, fmt.Errorf("encode V3 exact input: %w", err)
	}
	v4Input, err := encodeV3FundedV4Plan(req, intermediate, zeroForOne, minV4Price)
	if err != nil {
		return Call{}, err
	}
	data, err := universalRouterABI.Pack("execute", []byte{CommandV3SwapExactIn, CommandV4Swap}, [][]byte{v3Input, v4Input}, new(big.Int).SetUint64(req.Deadline))
	if err != nil {
		return Call{}, fmt.Errorf("encode universal route: %w", err)
	}
	return Call{To: defaultAddresses.UniversalRouter, Data: data, Value: new(big.Int)}, nil
}

// BuildV4ToV3ExactInput sells a fixed ERC-20 input through V4, retains the
// intermediate currency in Universal Router, and consumes its full contract
// balance through V3. The complete route is one atomic transaction.
func BuildV4ToV3ExactInput(req V4ToV3ExactInputRequest) (Call, error) {
	if len(req.HookData) > MaxHookDataBytes {
		return Call{}, fmt.Errorf("hook data exceeds %d bytes", MaxHookDataBytes)
	}
	if err := validatePoolKey(req.V4PoolKey); err != nil {
		return Call{}, err
	}
	if req.CurrencyIn == (common.Address{}) {
		return Call{}, errors.New("V4 to V3 input must be ERC-20")
	}
	if err := validateUint(req.AmountIn, 128, true, "amount in"); err != nil {
		return Call{}, err
	}
	if err := validateUint(req.V4AmountOutMinimum, 128, false, "V4 minimum amount out"); err != nil {
		return Call{}, err
	}
	if err := validateUint(req.V3AmountOutMinimum, 256, false, "V3 minimum amount out"); err != nil {
		return Call{}, err
	}
	if req.Deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	if len(req.V3Path) == 0 || len(req.V3Path) > MaxDynamicItems {
		return Call{}, errors.New("V3 path must contain at least one hop")
	}
	if len(req.V3MinHopPricesX36) != 0 && len(req.V3MinHopPricesX36) != len(req.V3Path) {
		return Call{}, ErrMismatchedLengths
	}
	for index, price := range req.V3MinHopPricesX36 {
		if err := validateUint(price, 256, false, fmt.Sprintf("V3 minimum hop price %d", index)); err != nil {
			return Call{}, err
		}
	}

	intermediate, zeroForOne, err := v4OutputCurrency(req.V4PoolKey, req.CurrencyIn)
	if err != nil {
		return Call{}, err
	}
	if req.V3Path[0].TokenIn != intermediate {
		return Call{}, errors.New("V3 path does not consume the V4 output currency")
	}
	path, _, err := encodeV3Path(req.V3Path)
	if err != nil {
		return Call{}, err
	}
	minV4Price := cloneBig(req.V4MinHopPriceX36)
	if err := validateUint(minV4Price, 256, false, "V4 minimum hop price"); err != nil {
		return Call{}, err
	}

	v4Input, err := encodeV4FundedV3Plan(req, intermediate, zeroForOne, minV4Price)
	if err != nil {
		return Call{}, err
	}
	v3Input, err := v3ExactInputArgs.Pack(addressSender, new(big.Int).Set(actionContractBalance), cloneBig(req.V3AmountOutMinimum), path, false, cloneBigSlice(req.V3MinHopPricesX36))
	if err != nil {
		return Call{}, fmt.Errorf("encode V3 exact input: %w", err)
	}
	data, err := universalRouterABI.Pack("execute", []byte{CommandV4Swap, CommandV3SwapExactIn}, [][]byte{v4Input, v3Input}, new(big.Int).SetUint64(req.Deadline))
	if err != nil {
		return Call{}, fmt.Errorf("encode universal route: %w", err)
	}
	return Call{To: defaultAddresses.UniversalRouter, Data: data, Value: new(big.Int)}, nil
}

func v4OutputCurrency(key PoolKey, currencyIn common.Address) (common.Address, bool, error) {
	switch currencyIn {
	case key.Currency0:
		return key.Currency1, true, nil
	case key.Currency1:
		return key.Currency0, false, nil
	default:
		return common.Address{}, false, ErrCurrencyNotInPool
	}
}

func encodeV4FundedV3Plan(req V4ToV3ExactInputRequest, intermediate common.Address, zeroForOne bool, minV4Price *big.Int) ([]byte, error) {
	swap, err := v4ActionArgs.Pack(exactInputSingleABI{
		PoolKey: toPoolKeyABI(req.V4PoolKey), ZeroForOne: zeroForOne,
		AmountIn: cloneBig(req.AmountIn), AmountOutMinimum: cloneBig(req.V4AmountOutMinimum),
		MinHopPriceX36: minV4Price, HookData: append([]byte(nil), req.HookData...),
	})
	if err != nil {
		return nil, fmt.Errorf("encode V4 swap: %w", err)
	}
	settle, err := addressUint256Args.Pack(req.CurrencyIn, new(big.Int).Set(maxUint256))
	if err != nil {
		return nil, fmt.Errorf("encode V4 settle: %w", err)
	}
	take, err := addressAddressUint256Args.Pack(intermediate, addressThis, new(big.Int))
	if err != nil {
		return nil, fmt.Errorf("encode V4 take: %w", err)
	}
	plan, err := v4PlanArgs.Pack([]byte{ActionSwapExactInSingle, ActionSettleAll, ActionTake}, [][]byte{swap, settle, take})
	if err != nil {
		return nil, fmt.Errorf("encode V4 plan: %w", err)
	}
	return plan, nil
}

func encodeV3Path(hops []V3Hop) ([]byte, common.Address, error) {
	path := make([]byte, 20+23*len(hops))
	for index, hop := range hops {
		if hop.TokenIn == (common.Address{}) || hop.TokenOut == (common.Address{}) || hop.TokenIn == hop.TokenOut || hop.Fee == 0 || hop.Fee > 0xffffff {
			return nil, common.Address{}, fmt.Errorf("invalid V3 hop %d", index)
		}
		if index > 0 && hops[index-1].TokenOut != hop.TokenIn {
			return nil, common.Address{}, fmt.Errorf("disconnected V3 hop %d", index)
		}
		if index == 0 {
			copy(path[:20], hop.TokenIn[:])
		}
		offset := 20 + 23*index
		path[offset] = byte(hop.Fee >> 16)
		path[offset+1] = byte(hop.Fee >> 8)
		path[offset+2] = byte(hop.Fee)
		copy(path[offset+3:offset+23], hop.TokenOut[:])
	}
	return path, hops[len(hops)-1].TokenOut, nil
}

func encodeV3FundedV4Plan(req V3ToV4ExactInputRequest, intermediate common.Address, zeroForOne bool, minV4Price *big.Int) ([]byte, error) {
	settle, err := addressUint256BoolArgs.Pack(intermediate, new(big.Int).Set(actionContractBalance), false)
	if err != nil {
		return nil, fmt.Errorf("encode V4 settle: %w", err)
	}
	swap, err := v4ActionArgs.Pack(exactInputSingleABI{
		PoolKey: toPoolKeyABI(req.V4PoolKey), ZeroForOne: zeroForOne,
		AmountIn: new(big.Int), AmountOutMinimum: cloneBig(req.AmountOutMinimum),
		MinHopPriceX36: minV4Price, HookData: append([]byte(nil), req.HookData...),
	})
	if err != nil {
		return nil, fmt.Errorf("encode V4 swap: %w", err)
	}
	take, err := addressUint256Args.Pack(req.CurrencyOut, cloneBig(req.AmountOutMinimum))
	if err != nil {
		return nil, fmt.Errorf("encode V4 take: %w", err)
	}
	plan, err := v4PlanArgs.Pack([]byte{ActionSettle, ActionSwapExactInSingle, ActionTakeAll}, [][]byte{settle, swap, take})
	if err != nil {
		return nil, fmt.Errorf("encode V4 plan: %w", err)
	}
	return plan, nil
}

func encodeRouterFundedV4Plan(key PoolKey, currencyOut common.Address, amountOutMinimum, minV4Price *big.Int, hookData []byte, zeroForOne bool) ([]byte, error) {
	settle, err := addressUint256BoolArgs.Pack(common.Address{}, new(big.Int).Set(actionContractBalance), false)
	if err != nil {
		return nil, fmt.Errorf("encode native V4 settle: %w", err)
	}
	swap, err := v4ActionArgs.Pack(exactInputSingleABI{
		PoolKey: toPoolKeyABI(key), ZeroForOne: zeroForOne,
		AmountIn: new(big.Int), AmountOutMinimum: cloneBig(amountOutMinimum),
		MinHopPriceX36: minV4Price, HookData: append([]byte(nil), hookData...),
	})
	if err != nil {
		return nil, fmt.Errorf("encode V4 swap: %w", err)
	}
	take, err := addressUint256Args.Pack(currencyOut, cloneBig(amountOutMinimum))
	if err != nil {
		return nil, fmt.Errorf("encode V4 take: %w", err)
	}
	plan, err := v4PlanArgs.Pack([]byte{ActionSettle, ActionSwapExactInSingle, ActionTakeAll}, [][]byte{settle, swap, take})
	if err != nil {
		return nil, fmt.Errorf("encode V4 plan: %w", err)
	}
	return plan, nil
}

func cloneBigSlice(values []*big.Int) []*big.Int {
	result := make([]*big.Int, len(values))
	for index, value := range values {
		result[index] = cloneBig(value)
	}
	return result
}

func toPoolKeyABI(key PoolKey) poolKeyABI {
	return poolKeyABI{
		Currency0:   key.Currency0,
		Currency1:   key.Currency1,
		Fee:         new(big.Int).SetUint64(uint64(key.Fee)),
		TickSpacing: big.NewInt(int64(key.TickSpacing)),
		Hooks:       key.Hooks,
	}
}
