package rbhtrade

import (
	"bytes"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestBuildV3ToV4ExactInput(t *testing.T) {
	usdg := DefaultAddressBook().USDG
	quote := common.HexToAddress("0x0000000000000000000000000000000000000010")
	token := common.HexToAddress("0x0000000000000000000000000000000000000020")
	key := PoolKey{Currency0: quote, Currency1: token, Fee: 0x800000, TickSpacing: 200, Hooks: DefaultAddressBook().PonsMemeHook}
	req := V3ToV4ExactInputRequest{
		V3Path:    []V3Hop{{TokenIn: usdg, TokenOut: quote, Fee: 500}},
		V4PoolKey: key, CurrencyOut: token, AmountIn: big.NewInt(1_000_000),
		V3AmountOutMinimum: new(big.Int), AmountOutMinimum: big.NewInt(123), Deadline: 456,
	}
	call, err := BuildV3ToV4ExactInput(req)
	if err != nil {
		t.Fatal(err)
	}
	if call.To != DefaultAddressBook().UniversalRouter || call.Value.Sign() != 0 {
		t.Fatalf("unexpected call destination/value: %#v", call)
	}
	outer, err := universalRouterABI.Methods["execute"].Inputs.Unpack(call.Data[4:])
	if err != nil {
		t.Fatal(err)
	}
	commands := outer[0].([]byte)
	inputs := outer[1].([][]byte)
	if !bytes.Equal(commands, []byte{CommandV3SwapExactIn, CommandV4Swap}) || len(inputs) != 2 {
		t.Fatalf("unexpected universal commands: %x", commands)
	}
	v3Values, err := v3ExactInputArgs.Unpack(inputs[0])
	if err != nil {
		t.Fatal(err)
	}
	path := v3Values[3].([]byte)
	wantPath := append(append(append([]byte{}, usdg.Bytes()...), 0x00, 0x01, 0xf4), quote.Bytes()...)
	if v3Values[0].(common.Address) != addressThis || v3Values[1].(*big.Int).Cmp(req.AmountIn) != 0 || !v3Values[4].(bool) || !bytes.Equal(path, wantPath) {
		t.Fatalf("unexpected V3 input: %#v", v3Values)
	}
	plan, err := v4PlanArgs.Unpack(inputs[1])
	if err != nil {
		t.Fatal(err)
	}
	actions := plan[0].([]byte)
	params := plan[1].([][]byte)
	if !bytes.Equal(actions, []byte{ActionSettle, ActionSwapExactInSingle, ActionTakeAll}) || len(params) != 3 {
		t.Fatalf("unexpected V4 plan: %x", actions)
	}
	settle, err := addressUint256BoolArgs.Unpack(params[0])
	if err != nil {
		t.Fatal(err)
	}
	if settle[0].(common.Address) != quote || settle[1].(*big.Int).Cmp(actionContractBalance) != 0 || settle[2].(bool) {
		t.Fatalf("unexpected router-funded settle: %#v", settle)
	}
	swap, err := v4ActionArgs.Unpack(params[1])
	if err != nil {
		t.Fatal(err)
	}
	decoded := swap[0].(struct {
		PoolKey struct {
			Currency0   common.Address `json:"currency0"`
			Currency1   common.Address `json:"currency1"`
			Fee         *big.Int       `json:"fee"`
			TickSpacing *big.Int       `json:"tickSpacing"`
			Hooks       common.Address `json:"hooks"`
		} `json:"poolKey"`
		ZeroForOne       bool     `json:"zeroForOne"`
		AmountIn         *big.Int `json:"amountIn"`
		AmountOutMinimum *big.Int `json:"amountOutMinimum"`
		MinHopPriceX36   *big.Int `json:"minHopPriceX36"`
		HookData         []byte   `json:"hookData"`
	})
	if !decoded.ZeroForOne || decoded.AmountIn.Sign() != 0 || decoded.AmountOutMinimum.Cmp(req.AmountOutMinimum) != 0 {
		t.Fatalf("V4 swap did not consume OPEN_DELTA: %#v", decoded)
	}
}

func TestBuildWETHToNativeV4ExactInput(t *testing.T) {
	token := common.HexToAddress("0x0000000000000000000000000000000000000020")
	req := WETHToNativeV4ExactInputRequest{
		V4PoolKey:   PoolKey{Currency0: common.Address{}, Currency1: token, Fee: 3_000, TickSpacing: 60},
		CurrencyOut: token, AmountIn: big.NewInt(1_000), AmountOutMinimum: big.NewInt(123), Deadline: 456,
	}
	call, err := BuildWETHToNativeV4ExactInput(req)
	if err != nil {
		t.Fatal(err)
	}
	if call.To != DefaultAddressBook().UniversalRouter || call.Value.Sign() != 0 {
		t.Fatalf("unexpected call destination/value: %#v", call)
	}
	outer, err := universalRouterABI.Methods["execute"].Inputs.Unpack(call.Data[4:])
	if err != nil {
		t.Fatal(err)
	}
	commands := outer[0].([]byte)
	inputs := outer[1].([][]byte)
	if !bytes.Equal(commands, []byte{CommandPermit2Transfer, CommandUnwrapWETH, CommandV4Swap}) || len(inputs) != 3 {
		t.Fatalf("unexpected universal commands: %x", commands)
	}
	transfer, err := addressAddressUint160Args.Unpack(inputs[0])
	if err != nil {
		t.Fatal(err)
	}
	if transfer[0].(common.Address) != DefaultAddressBook().WETH || transfer[1].(common.Address) != addressThis || transfer[2].(*big.Int).Cmp(req.AmountIn) != 0 {
		t.Fatalf("unexpected Permit2 transfer: %#v", transfer)
	}
	unwrap, err := addressUint256Args.Unpack(inputs[1])
	if err != nil {
		t.Fatal(err)
	}
	if unwrap[0].(common.Address) != addressThis || unwrap[1].(*big.Int).Cmp(req.AmountIn) != 0 {
		t.Fatalf("unexpected WETH unwrap: %#v", unwrap)
	}
	plan, err := v4PlanArgs.Unpack(inputs[2])
	if err != nil {
		t.Fatal(err)
	}
	actions := plan[0].([]byte)
	params := plan[1].([][]byte)
	if !bytes.Equal(actions, []byte{ActionSettle, ActionSwapExactInSingle, ActionTakeAll}) || len(params) != 3 {
		t.Fatalf("unexpected V4 plan: %x", actions)
	}
	settle, err := addressUint256BoolArgs.Unpack(params[0])
	if err != nil {
		t.Fatal(err)
	}
	if settle[0].(common.Address) != (common.Address{}) || settle[1].(*big.Int).Cmp(actionContractBalance) != 0 || settle[2].(bool) {
		t.Fatalf("unexpected native settle: %#v", settle)
	}
	swap, err := v4ActionArgs.Unpack(params[1])
	if err != nil {
		t.Fatal(err)
	}
	decoded := swap[0].(struct {
		PoolKey struct {
			Currency0   common.Address `json:"currency0"`
			Currency1   common.Address `json:"currency1"`
			Fee         *big.Int       `json:"fee"`
			TickSpacing *big.Int       `json:"tickSpacing"`
			Hooks       common.Address `json:"hooks"`
		} `json:"poolKey"`
		ZeroForOne       bool     `json:"zeroForOne"`
		AmountIn         *big.Int `json:"amountIn"`
		AmountOutMinimum *big.Int `json:"amountOutMinimum"`
		MinHopPriceX36   *big.Int `json:"minHopPriceX36"`
		HookData         []byte   `json:"hookData"`
	})
	if !decoded.ZeroForOne || decoded.AmountIn.Sign() != 0 || decoded.AmountOutMinimum.Cmp(req.AmountOutMinimum) != 0 {
		t.Fatalf("V4 swap did not consume native OPEN_DELTA: %#v", decoded)
	}
}

func TestBuildWETHToNativeV4ExactInputRejectsNonNativePool(t *testing.T) {
	token := common.HexToAddress("0x20")
	quote := common.HexToAddress("0x10")
	_, err := BuildWETHToNativeV4ExactInput(WETHToNativeV4ExactInputRequest{
		V4PoolKey:   PoolKey{Currency0: quote, Currency1: token, Fee: 3_000, TickSpacing: 60},
		CurrencyOut: token, AmountIn: big.NewInt(1), AmountOutMinimum: new(big.Int), Deadline: 1,
	})
	if err == nil {
		t.Fatal("non-native pool was accepted")
	}
}

func TestBuildV3ToV4ExactInputRejectsInvalidRoutes(t *testing.T) {
	usdg := DefaultAddressBook().USDG
	quote := common.HexToAddress("0x10")
	token := common.HexToAddress("0x20")
	other := common.HexToAddress("0x30")
	base := V3ToV4ExactInputRequest{
		V3Path:      []V3Hop{{TokenIn: usdg, TokenOut: quote, Fee: 500}},
		V4PoolKey:   PoolKey{Currency0: quote, Currency1: token, Fee: 3_000, TickSpacing: 60},
		CurrencyOut: token, AmountIn: big.NewInt(1), V3AmountOutMinimum: new(big.Int),
		AmountOutMinimum: new(big.Int), Deadline: 1,
	}
	tests := []V3ToV4ExactInputRequest{
		{V4PoolKey: base.V4PoolKey, CurrencyOut: token, AmountIn: big.NewInt(1), V3AmountOutMinimum: new(big.Int), AmountOutMinimum: new(big.Int), Deadline: 1},
		func() V3ToV4ExactInputRequest {
			value := base
			value.V3Path = []V3Hop{{TokenIn: usdg, TokenOut: quote, Fee: 0}}
			return value
		}(),
		func() V3ToV4ExactInputRequest {
			value := base
			value.V3Path = []V3Hop{{TokenIn: usdg, TokenOut: quote, Fee: 500}, {TokenIn: other, TokenOut: token, Fee: 500}}
			return value
		}(),
		func() V3ToV4ExactInputRequest {
			value := base
			value.V3Path = []V3Hop{{TokenIn: usdg, TokenOut: other, Fee: 500}}
			return value
		}(),
		func() V3ToV4ExactInputRequest {
			value := base
			value.AmountIn = new(big.Int).Lsh(big.NewInt(1), 160)
			return value
		}(),
	}
	for index, request := range tests {
		if _, err := BuildV3ToV4ExactInput(request); err == nil {
			t.Fatalf("case %d unexpectedly succeeded", index)
		}
	}
}

func TestBuildV4ToV3ExactInput(t *testing.T) {
	usdg := DefaultAddressBook().USDG
	quote := common.HexToAddress("0x0000000000000000000000000000000000000010")
	token := common.HexToAddress("0x0000000000000000000000000000000000000020")
	key := PoolKey{Currency0: quote, Currency1: token, Fee: 0x800000, TickSpacing: 200, Hooks: DefaultAddressBook().PonsMemeHook}
	req := V4ToV3ExactInputRequest{
		V4PoolKey: key, CurrencyIn: token, AmountIn: big.NewInt(123), V4AmountOutMinimum: big.NewInt(10),
		V3Path: []V3Hop{{TokenIn: quote, TokenOut: usdg, Fee: 500}}, V3AmountOutMinimum: big.NewInt(9), Deadline: 456,
	}
	call, err := BuildV4ToV3ExactInput(req)
	if err != nil {
		t.Fatal(err)
	}
	if call.To != DefaultAddressBook().UniversalRouter || call.Value.Sign() != 0 {
		t.Fatalf("unexpected call destination/value: %#v", call)
	}
	outer, err := universalRouterABI.Methods["execute"].Inputs.Unpack(call.Data[4:])
	if err != nil {
		t.Fatal(err)
	}
	commands := outer[0].([]byte)
	inputs := outer[1].([][]byte)
	if !bytes.Equal(commands, []byte{CommandV4Swap, CommandV3SwapExactIn}) || len(inputs) != 2 {
		t.Fatalf("unexpected universal commands: %x", commands)
	}
	plan, err := v4PlanArgs.Unpack(inputs[0])
	if err != nil {
		t.Fatal(err)
	}
	actions := plan[0].([]byte)
	params := plan[1].([][]byte)
	if !bytes.Equal(actions, []byte{ActionSwapExactInSingle, ActionSettleAll, ActionTake}) || len(params) != 3 {
		t.Fatalf("unexpected V4 plan: %x", actions)
	}
	take, err := addressAddressUint256Args.Unpack(params[2])
	if err != nil {
		t.Fatal(err)
	}
	if take[0].(common.Address) != quote || take[1].(common.Address) != addressThis || take[2].(*big.Int).Sign() != 0 {
		t.Fatalf("V4 output was not retained by Universal Router: %#v", take)
	}
	v3Values, err := v3ExactInputArgs.Unpack(inputs[1])
	if err != nil {
		t.Fatal(err)
	}
	wantPath := append(append(append([]byte{}, quote.Bytes()...), 0x00, 0x01, 0xf4), usdg.Bytes()...)
	if v3Values[0].(common.Address) != addressSender || v3Values[1].(*big.Int).Cmp(actionContractBalance) != 0 || v3Values[2].(*big.Int).Cmp(req.V3AmountOutMinimum) != 0 || !bytes.Equal(v3Values[3].([]byte), wantPath) || v3Values[4].(bool) {
		t.Fatalf("V3 input does not consume router balance: %#v", v3Values)
	}
}

func TestBuildV4ToV3ExactInputRejectsDisconnectedRoute(t *testing.T) {
	quote := common.HexToAddress("0x10")
	token := common.HexToAddress("0x20")
	other := common.HexToAddress("0x30")
	request := V4ToV3ExactInputRequest{
		V4PoolKey:  PoolKey{Currency0: quote, Currency1: token, Fee: 3_000, TickSpacing: 60},
		CurrencyIn: token, AmountIn: big.NewInt(1), V4AmountOutMinimum: new(big.Int),
		V3Path: []V3Hop{{TokenIn: other, TokenOut: DefaultAddressBook().USDG, Fee: 500}}, V3AmountOutMinimum: new(big.Int), Deadline: 1,
	}
	if _, err := BuildV4ToV3ExactInput(request); err == nil {
		t.Fatal("V3 path disconnected from V4 output was accepted")
	}
	request.V3Path = []V3Hop{{TokenIn: quote, TokenOut: DefaultAddressBook().USDG, Fee: 500}}
	request.CurrencyIn = common.Address{}
	if _, err := BuildV4ToV3ExactInput(request); err == nil {
		t.Fatal("native V4 input was accepted for V4 to V3 route")
	}
}
