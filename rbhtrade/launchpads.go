package rbhtrade

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

const (
	letsCashBuySelector = "f890c82b"
	protocolFeeBPSBase  = uint32(10_000)
	// Varo's immutable launchpad bytecode exposes POOL_FEE() == 200 pips.
	VaroPoolFeePips           = uint32(200)
	VaroPoolFeeBPS            = uint32(2)
	FlapBondingProtocolFeeBPS = uint32(100)
	FlapGraduatedV2FeeBPS     = uint32(30)
	VirtualsV2PoolFeeBPS      = uint32(30)
	// The pinned Robinhood GMGN Router takes exactly 1%: before the first hop
	// on native buys and from final output on sells. Both placements are
	// independently visible in confirmed Robinhood transactions.
	GMGNRouterFeeBPS        = uint32(100)
	GMGNRouteKindUniswapV3  = uint8(1)
	GMGNRouteKindFlapPortal = uint8(6)
)

const varoRouterABIJSON = `[{"type":"function","name":"buy","stateMutability":"payable","inputs":[{"name":"pool","type":"address"},{"name":"minAmountOut","type":"uint256"},{"name":"deadline","type":"uint256"}],"outputs":[]},{"type":"function","name":"sell","stateMutability":"nonpayable","inputs":[{"name":"pool","type":"address"},{"name":"token","type":"address"},{"name":"amountIn","type":"uint256"},{"name":"minAmountOut","type":"uint256"},{"name":"deadline","type":"uint256"}],"outputs":[]}]`
const virtualsRouterABIJSON = `[{"type":"function","name":"sell","stateMutability":"nonpayable","inputs":[{"name":"token","type":"address"},{"name":"amountIn","type":"uint256"},{"name":"minIntermediateAmountOut","type":"uint256"},{"name":"minAmountOut","type":"uint256"},{"name":"deadline","type":"uint256"}],"outputs":[]}]`
const flapPortalABIJSON = `[{"type":"function","name":"swapExactInput","stateMutability":"payable","inputs":[{"name":"params","type":"tuple","components":[{"name":"inputToken","type":"address"},{"name":"outputToken","type":"address"},{"name":"inputAmount","type":"uint256"},{"name":"minOutputAmount","type":"uint256"},{"name":"permitData","type":"bytes"}]}],"outputs":[{"name":"outputAmount","type":"uint256"}]}]`
const uniswapV2RouterABIJSON = `[{"type":"function","name":"swapExactETHForTokensSupportingFeeOnTransferTokens","stateMutability":"payable","inputs":[{"name":"amountOutMin","type":"uint256"},{"name":"path","type":"address[]"},{"name":"to","type":"address"},{"name":"deadline","type":"uint256"}],"outputs":[]},{"type":"function","name":"swapExactTokensForETHSupportingFeeOnTransferTokens","stateMutability":"nonpayable","inputs":[{"name":"amountIn","type":"uint256"},{"name":"amountOutMin","type":"uint256"},{"name":"path","type":"address[]"},{"name":"to","type":"address"},{"name":"deadline","type":"uint256"}],"outputs":[]}]`
const gmgnRouterABIJSON = `[{"type":"function","name":"swap","stateMutability":"payable","inputs":[{"name":"routes","type":"tuple[]","components":[{"name":"kind","type":"uint8"},{"name":"tokenIn","type":"address"},{"name":"tokenOut","type":"address"},{"name":"pool","type":"address"},{"name":"fee","type":"uint24"},{"name":"tickSpacing","type":"int24"},{"name":"hook","type":"address"},{"name":"hookData","type":"bytes"},{"name":"router","type":"address"},{"name":"poolId","type":"bytes32"}]},{"name":"recipient","type":"address"},{"name":"amountIn","type":"uint256"},{"name":"minAmountOut","type":"uint256"},{"name":"deadline","type":"uint256"}],"outputs":[]}]`

var (
	varoRouterABI      = mustParseABI(varoRouterABIJSON)
	virtualsRouterABI  = mustParseABI(virtualsRouterABIJSON)
	flapPortalABI      = mustParseABI(flapPortalABIJSON)
	uniswapV2RouterABI = mustParseABI(uniswapV2RouterABIJSON)
	gmgnRouterABI      = mustParseABI(gmgnRouterABIJSON)
)

// ProtocolFeePolicy is populated from Feed/WS launch and pool-creation events.
// Verified must only be set when every buy-side fee component is known.
type ProtocolFeePolicy struct {
	PoolFeeBPS  uint32
	HookFeeBPS  uint32
	TokenTaxBPS uint32
	Verified    bool
}

// BuildFlapGraduatedV2Buy routes directly through the official Robinhood
// Uniswap V2Router02 and avoids GMGN's additional handling fee. The
// fee-on-transfer entry point is required for Flap Tax Token V3 outputs.
func BuildFlapGraduatedV2Buy(token, recipient common.Address, minAmountOut *big.Int, deadline uint64, value *big.Int) (Call, error) {
	if err := validateAddress(token, "token"); err != nil {
		return Call{}, err
	}
	if err := validateAddress(recipient, "recipient"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minAmountOut, 256, true, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if err := validateUint(value, 256, true, "value"); err != nil {
		return Call{}, err
	}
	if deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	data, err := uniswapV2RouterABI.Pack("swapExactETHForTokensSupportingFeeOnTransferTokens", cloneBig(minAmountOut), []common.Address{defaultAddresses.WETH, token}, recipient, new(big.Int).SetUint64(deadline))
	if err != nil {
		return Call{}, fmt.Errorf("encode Flap graduated V2 buy: %w", err)
	}
	return Call{To: defaultAddresses.UniswapV2Router, Data: data, Value: cloneBig(value)}, nil
}

func BuildFlapGraduatedV2Sell(token, recipient common.Address, amountIn, minAmountOut *big.Int, deadline uint64) (Call, error) {
	if err := validateAddress(token, "token"); err != nil {
		return Call{}, err
	}
	if err := validateAddress(recipient, "recipient"); err != nil {
		return Call{}, err
	}
	if err := validateUint(amountIn, 256, true, "amount in"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minAmountOut, 256, true, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	data, err := uniswapV2RouterABI.Pack("swapExactTokensForETHSupportingFeeOnTransferTokens", cloneBig(amountIn), cloneBig(minAmountOut), []common.Address{token, defaultAddresses.WETH}, recipient, new(big.Int).SetUint64(deadline))
	if err != nil {
		return Call{}, fmt.Errorf("encode Flap graduated V2 sell: %w", err)
	}
	return Call{To: defaultAddresses.UniswapV2Router, Data: data, Value: new(big.Int)}, nil
}

func (p ProtocolFeePolicy) TotalBuyFeeBPS() (uint32, error) {
	total := uint64(p.PoolFeeBPS) + uint64(p.HookFeeBPS) + uint64(p.TokenTaxBPS)
	if total >= uint64(protocolFeeBPSBase) {
		return 0, ErrInvalidBPS
	}
	return uint32(total), nil
}

// ValidateBuyFeePolicy is intentionally fail-closed and performs no RPC reads.
func ValidateBuyFeePolicy(policy ProtocolFeePolicy, maxBPS uint32) error {
	if !policy.Verified {
		return ErrUnverifiedProtocolFee
	}
	if maxBPS == 0 || maxBPS >= protocolFeeBPSBase {
		return ErrInvalidBPS
	}
	total, err := policy.TotalBuyFeeBPS()
	if err != nil {
		return err
	}
	if total > maxBPS {
		return fmt.Errorf("got %d BPS, maximum %d BPS: %w", total, maxBPS, ErrProtocolFeeTooHigh)
	}
	return nil
}

// QuoteLetsCashV4ExactInput applies the event-derived Hook fee to the input
// before running V4 core math, matching the protocol's settlement order.
func QuoteLetsCashV4ExactInput(state V4PoolState, currencyIn common.Address, amountIn *big.Int, hookFeeBPS uint32) (*big.Int, error) {
	if state.PoolKey.Hooks != defaultAddresses.LetsCashHook || hookFeeBPS >= protocolFeeBPSBase || amountIn == nil || amountIn.Sign() <= 0 {
		return nil, ErrInvalidV4State
	}
	effective := new(big.Int).Mul(amountIn, new(big.Int).SetUint64(uint64(protocolFeeBPSBase-hookFeeBPS)))
	effective.Div(effective, new(big.Int).SetUint64(uint64(protocolFeeBPSBase)))
	if effective.Sign() <= 0 {
		return nil, ErrInvalidV4State
	}
	state.HookFeeBPS = 0
	state.CreatorTaxBPS = 0
	return QuoteV4ExactInput(state, currencyIn, effective)
}

type LetsCashBuyRequest struct {
	Token        common.Address
	TickSpacing  int64
	Hook         common.Address
	MinAmountOut *big.Int
	MaxFeeBPS    uint16
	Value        *big.Int
}

type flapExactInputABI struct {
	InputToken      common.Address `abi:"inputToken"`
	OutputToken     common.Address `abi:"outputToken"`
	InputAmount     *big.Int       `abi:"inputAmount"`
	MinOutputAmount *big.Int       `abi:"minOutputAmount"`
	PermitData      []byte         `abi:"permitData"`
}

func BuildFlapSwapExactInput(inputToken, outputToken common.Address, inputAmount, minOutputAmount *big.Int, permitData []byte, value *big.Int) (Call, error) {
	if inputToken == outputToken || outputToken == (common.Address{}) && inputToken == (common.Address{}) {
		return Call{}, ErrSameCurrency
	}
	if err := validateUint(inputAmount, 256, true, "input amount"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minOutputAmount, 256, true, "minimum output amount"); err != nil {
		return Call{}, err
	}
	if len(permitData) > MaxDynamicPayloadBytes {
		return Call{}, ErrInvalidTransaction
	}
	if err := validateUint(value, 256, false, "value"); err != nil {
		return Call{}, err
	}
	if inputToken == (common.Address{}) {
		if value == nil || value.Cmp(inputAmount) != 0 {
			return Call{}, fmt.Errorf("Flap native input must equal transaction value: %w", ErrInvalidAmount)
		}
	} else if value != nil && value.Sign() != 0 {
		return Call{}, fmt.Errorf("Flap ERC-20 input cannot carry native value: %w", ErrInvalidAmount)
	}
	params := flapExactInputABI{InputToken: inputToken, OutputToken: outputToken, InputAmount: cloneBig(inputAmount), MinOutputAmount: cloneBig(minOutputAmount), PermitData: append([]byte(nil), permitData...)}
	data, err := flapPortalABI.Pack("swapExactInput", params)
	if err != nil {
		return Call{}, fmt.Errorf("encode Flap swap: %w", err)
	}
	return Call{To: defaultAddresses.FlapController, Data: data, Value: cloneBig(value)}, nil
}

// BuildLetsCashBuy encodes the router's compact buy format, including its
// on-chain maximum fee/slippage guard. Fee policy verification still belongs
// before this builder is called.
func BuildLetsCashBuy(req LetsCashBuyRequest) (Call, error) {
	if err := validateAddress(req.Token, "token"); err != nil {
		return Call{}, err
	}
	if err := validateAddress(req.Hook, "hook"); err != nil {
		return Call{}, err
	}
	if req.TickSpacing <= 0 || req.TickSpacing >= 1<<47 {
		return Call{}, ErrInvalidPoolKey
	}
	if err := validateUint(req.MinAmountOut, 128, true, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if req.MaxFeeBPS == 0 || req.MaxFeeBPS >= uint16(protocolFeeBPSBase) {
		return Call{}, ErrInvalidBPS
	}
	if err := validateUint(req.Value, 256, true, "value"); err != nil {
		return Call{}, err
	}
	selector := common.FromHex("0x" + letsCashBuySelector)
	data := make([]byte, 4+20+6+20+16+2)
	copy(data[:4], selector)
	copy(data[4:24], req.Token[:])
	tick := uint64(req.TickSpacing)
	for i := 0; i < 6; i++ {
		data[29-i] = byte(tick)
		tick >>= 8
	}
	copy(data[30:50], req.Hook[:])
	minOut := req.MinAmountOut.Bytes()
	copy(data[66-len(minOut):66], minOut)
	binary.BigEndian.PutUint16(data[66:68], req.MaxFeeBPS)
	return Call{To: defaultAddresses.LetsCashRouter, Data: data, Value: cloneBig(req.Value)}, nil
}

func BuildVaroBuy(pool common.Address, minAmountOut *big.Int, deadline uint64, value *big.Int) (Call, error) {
	if err := validateAddress(pool, "pool"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minAmountOut, 256, true, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	if err := validateUint(value, 256, true, "value"); err != nil {
		return Call{}, err
	}
	data, err := varoRouterABI.Pack("buy", pool, cloneBig(minAmountOut), new(big.Int).SetUint64(deadline))
	if err != nil {
		return Call{}, err
	}
	return Call{To: defaultAddresses.VaroRouter, Data: data, Value: cloneBig(value)}, nil
}

func BuildVaroSell(pool, token common.Address, amountIn, minAmountOut *big.Int, deadline uint64) (Call, error) {
	if err := validateAddress(pool, "pool"); err != nil {
		return Call{}, err
	}
	if err := validateAddress(token, "token"); err != nil {
		return Call{}, err
	}
	if err := validateUint(amountIn, 256, true, "amount in"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minAmountOut, 256, true, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	data, err := varoRouterABI.Pack("sell", pool, token, cloneBig(amountIn), cloneBig(minAmountOut), new(big.Int).SetUint64(deadline))
	if err != nil {
		return Call{}, err
	}
	return Call{To: defaultAddresses.VaroRouter, Data: data, Value: new(big.Int)}, nil
}

// BuildVirtualsNativeBuy encodes the deployed native router's five-word buy
// entry point. The selector and argument order are fixed from transaction
// 0x0cca724b09cc640da97b94979ec8b6ff4e024027eb34060c1c8ad6861b8f03d0.
// Its receipt also proves conservation across both swap legs: the router adds
// no buy fee beyond the V2 pool fee and the factory normal/anti-sniper taxes.
// Callers must still pin the deployed runtime before enabling this route.
func BuildVirtualsNativeBuy(token common.Address, minIntermediateAmountOut, minAmountOut *big.Int, deadline uint64, maxFeeBPS uint32, value *big.Int) (Call, error) {
	if err := validateAddress(token, "token"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minIntermediateAmountOut, 256, true, "minimum intermediate amount out"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minAmountOut, 256, true, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	if err := validateUint(value, 256, true, "value"); err != nil {
		return Call{}, err
	}
	if maxFeeBPS == 0 || maxFeeBPS > 300 {
		return Call{}, ErrInvalidBPS
	}
	data := make([]byte, 4+5*abiWordSize)
	copy(data[:4], []byte{0x73, 0x46, 0xbe, 0x70})
	putAddressWord(data, 4, token)
	putBigWord(data, 4+abiWordSize, minIntermediateAmountOut)
	putBigWord(data, 4+2*abiWordSize, minAmountOut)
	putUint64Word(data, 4+3*abiWordSize, deadline)
	putUint64Word(data, 4+4*abiWordSize, uint64(maxFeeBPS))
	return Call{To: defaultAddresses.VirtualsRouter, Data: data, Value: cloneBig(value)}, nil
}

// BuildVirtualsBuy is kept for source compatibility. The deployed router
// infers amountIn from msg.value; final-output slippage remains enforced.
func BuildVirtualsBuy(token common.Address, amountIn, minAmountOut *big.Int, deadline uint64, value *big.Int) (Call, error) {
	if err := validateUint(amountIn, 256, true, "amount in"); err != nil {
		return Call{}, err
	}
	if value == nil || amountIn.Cmp(value) != 0 {
		return Call{}, fmt.Errorf("Virtuals amount in must equal transaction value: %w", ErrInvalidAmount)
	}
	return BuildVirtualsNativeBuy(token, big.NewInt(1), minAmountOut, deadline, 300, value)
}

// BuildVirtualsSell encodes the deployed native router's two-hop sell entry
// point: token -> VIRTUAL -> WETH. Transaction
// 0x17902850ebca31a4f5d8551ed84a1a70af2dbb8da2797bd71eca4c999fa57979
// proves the two independent minimums and deadline argument order.
func BuildVirtualsSell(token common.Address, amountIn, minIntermediateAmountOut, minAmountOut *big.Int, deadline uint64) (Call, error) {
	if err := validateAddress(token, "token"); err != nil {
		return Call{}, err
	}
	if err := validateUint(amountIn, 256, true, "amount in"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minIntermediateAmountOut, 256, true, "minimum intermediate amount out"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minAmountOut, 256, true, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	data, err := virtualsRouterABI.Pack("sell", token, cloneBig(amountIn), cloneBig(minIntermediateAmountOut), cloneBig(minAmountOut), new(big.Int).SetUint64(deadline))
	if err != nil {
		return Call{}, err
	}
	return Call{To: defaultAddresses.VirtualsRouter, Data: data, Value: new(big.Int)}, nil
}

type GMGNRoute struct {
	Kind        uint8
	TokenIn     common.Address
	TokenOut    common.Address
	Pool        common.Address
	Fee         uint32
	TickSpacing int32
	Hook        common.Address
	HookData    []byte
	Router      common.Address
	PoolID      common.Hash
}

type gmgnRouteABI struct {
	Kind        uint8          `abi:"kind"`
	TokenIn     common.Address `abi:"tokenIn"`
	TokenOut    common.Address `abi:"tokenOut"`
	Pool        common.Address `abi:"pool"`
	Fee         *big.Int       `abi:"fee"`
	TickSpacing *big.Int       `abi:"tickSpacing"`
	Hook        common.Address `abi:"hook"`
	HookData    []byte         `abi:"hookData"`
	Router      common.Address `abi:"router"`
	PoolID      common.Hash    `abi:"poolId"`
}

func ValidateGMGNRoute(route GMGNRoute) error {
	if route.TokenIn == (common.Address{}) || route.TokenOut == (common.Address{}) || route.TokenIn == route.TokenOut || route.Pool == (common.Address{}) || route.Fee > 0xffffff || route.TickSpacing < -8388608 || route.TickSpacing > 8388607 {
		return ErrInvalidPoolKey
	}
	if route.Hook != (common.Address{}) || len(route.HookData) != 0 || route.PoolID != (common.Hash{}) {
		return ErrUnverifiedProtocolFee
	}
	switch route.Kind {
	case GMGNRouteKindUniswapV3:
		if route.Fee == 0 || route.Fee >= 1_000_000 || route.TickSpacing <= 0 || (route.Router != (common.Address{}) && route.Router != defaultAddresses.V3SwapRouter02) {
			return ErrUnverifiedProtocolFee
		}
		return nil
	case GMGNRouteKindFlapPortal:
		// Observed Flap routes use the launch token itself as the pool key and
		// leave every generic AMM/custom-router field empty.
		if route.Pool != route.TokenIn && route.Pool != route.TokenOut || route.Fee != 0 || route.TickSpacing != 0 || route.Router != (common.Address{}) {
			return ErrUnverifiedProtocolFee
		}
		return nil
	default:
		// V4 (kind 2), Pons/custom (kind 27), hooks and opaque router
		// payloads stay fail-closed until a dedicated adapter proves fees.
		return ErrUnverifiedProtocolFee
	}
}

func validateGMGNRouteSequence(routes []GMGNRoute) error {
	for index, route := range routes {
		if err := ValidateGMGNRoute(route); err != nil {
			return fmt.Errorf("GMGN route %d: %w", index, err)
		}
		if index > 0 && routes[index-1].TokenOut != route.TokenIn {
			return fmt.Errorf("GMGN route %d is disconnected: %w", index, ErrInvalidPoolKey)
		}
	}
	return nil
}

func GMGNBuyFeePolicy(routes []GMGNRoute, tokenTaxBPS uint32) (ProtocolFeePolicy, error) {
	for _, route := range routes {
		if route.Kind == GMGNRouteKindFlapPortal {
			return ProtocolFeePolicy{}, ErrUnverifiedProtocolFee
		}
	}
	return gmgnBuyFeePolicy(routes, 0, tokenTaxBPS)
}

// GMGNFlapBuyFeePolicy accounts for every known fee in a USDG/V3 -> Flap
// route. The Flap Portal fee is separate from both the V3 LP fee and token tax.
func GMGNFlapBuyFeePolicy(routes []GMGNRoute, flapPortalFeeBPS, tokenTaxBPS uint32) (ProtocolFeePolicy, error) {
	flapRoutes := 0
	for _, route := range routes {
		if route.Kind == GMGNRouteKindFlapPortal {
			flapRoutes++
		}
	}
	if flapRoutes != 1 || len(routes) == 0 || routes[len(routes)-1].Kind != GMGNRouteKindFlapPortal || routes[len(routes)-1].Pool != routes[len(routes)-1].TokenOut {
		return ProtocolFeePolicy{}, ErrUnverifiedProtocolFee
	}
	return gmgnBuyFeePolicy(routes, flapPortalFeeBPS, tokenTaxBPS)
}

func gmgnBuyFeePolicy(routes []GMGNRoute, launchpadFeeBPS, tokenTaxBPS uint32) (ProtocolFeePolicy, error) {
	if len(routes) == 0 || len(routes) > MaxDynamicItems || tokenTaxBPS >= protocolFeeBPSBase {
		return ProtocolFeePolicy{}, ErrInvalidBPS
	}
	poolFee := uint64(0)
	if err := validateGMGNRouteSequence(routes); err != nil {
		return ProtocolFeePolicy{}, err
	}
	for _, route := range routes {
		if route.Kind == GMGNRouteKindUniswapV3 {
			// V3 fee is in hundredths of a basis point. Round upward so the
			// safety policy never understates a non-integral BPS tier.
			poolFee += uint64(route.Fee+99) / 100
		}
	}
	if poolFee >= uint64(protocolFeeBPSBase) || uint64(launchpadFeeBPS)+uint64(GMGNRouterFeeBPS) >= uint64(protocolFeeBPSBase) {
		return ProtocolFeePolicy{}, ErrInvalidBPS
	}
	policy := ProtocolFeePolicy{PoolFeeBPS: uint32(poolFee), HookFeeBPS: launchpadFeeBPS + GMGNRouterFeeBPS, TokenTaxBPS: tokenTaxBPS, Verified: true}
	if _, err := policy.TotalBuyFeeBPS(); err != nil {
		return ProtocolFeePolicy{}, err
	}
	return policy, nil
}

func BuildGMGNSwap(routes []GMGNRoute, recipient common.Address, amountIn, minAmountOut *big.Int, deadline uint64, value *big.Int) (Call, error) {
	if len(routes) == 0 || len(routes) > MaxDynamicItems {
		return Call{}, errors.New("GMGN routes must not be empty")
	}
	if err := validateUint(amountIn, 256, true, "amount in"); err != nil {
		return Call{}, err
	}
	if err := validateUint(minAmountOut, 256, true, "minimum amount out"); err != nil {
		return Call{}, err
	}
	if err := validateAddress(recipient, "recipient"); err != nil {
		return Call{}, err
	}
	if deadline == 0 {
		return Call{}, ErrExpiredDeadline
	}
	if err := validateUint(value, 256, false, "value"); err != nil {
		return Call{}, err
	}
	encoded := make([]gmgnRouteABI, len(routes))
	totalData := 0
	if err := validateGMGNRouteSequence(routes); err != nil {
		return Call{}, err
	}
	for i, route := range routes {
		totalData += len(route.HookData)
		encoded[i] = gmgnRouteABI{Kind: route.Kind, TokenIn: route.TokenIn, TokenOut: route.TokenOut, Pool: route.Pool, Fee: new(big.Int).SetUint64(uint64(route.Fee)), TickSpacing: big.NewInt(int64(route.TickSpacing)), Hook: route.Hook, HookData: append([]byte(nil), route.HookData...), Router: route.Router, PoolID: route.PoolID}
	}
	if value.Sign() > 0 {
		if routes[0].TokenIn != defaultAddresses.WETH || value.Cmp(amountIn) != 0 {
			return Call{}, fmt.Errorf("GMGN native funding is inconsistent: %w", ErrInvalidAmount)
		}
	} else if routes[0].TokenIn == (common.Address{}) {
		return Call{}, fmt.Errorf("GMGN ERC-20 funding token is missing: %w", ErrInvalidAmount)
	}
	if err := validateDynamicPayload("GMGN routes", len(routes), totalData); err != nil {
		return Call{}, err
	}
	data, err := gmgnRouterABI.Pack("swap", encoded, recipient, cloneBig(amountIn), cloneBig(minAmountOut), new(big.Int).SetUint64(deadline))
	if err != nil {
		return Call{}, fmt.Errorf("encode GMGN swap: %w", err)
	}
	return Call{To: defaultAddresses.GMGNRouter, Data: data, Value: cloneBig(value)}, nil
}
