package rbhtrade

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestValidateBuyFeePolicyFailsClosed(t *testing.T) {
	if !errors.Is(ValidateBuyFeePolicy(ProtocolFeePolicy{}, 300), ErrUnverifiedProtocolFee) {
		t.Fatal("unverified fee policy was accepted")
	}
	policy := ProtocolFeePolicy{PoolFeeBPS: 30, HookFeeBPS: 250, TokenTaxBPS: 20, Verified: true}
	if err := ValidateBuyFeePolicy(policy, 300); err != nil {
		t.Fatal(err)
	}
	policy.HookFeeBPS++
	if !errors.Is(ValidateBuyFeePolicy(policy, 300), ErrProtocolFeeTooHigh) {
		t.Fatal("fee above cap was accepted")
	}
}

func TestBuildLetsCashBuyMatchesObservedCompactLayout(t *testing.T) {
	request := LetsCashBuyRequest{
		Token: common.HexToAddress("0x7a5204507d139b7107a2370011749c11a9b37ecc"), TickSpacing: 200,
		Hook: common.HexToAddress("0x75a54357d9c78a2db19004a5fdc76c50f9242aec"), MinAmountOut: big.NewInt(1), MaxFeeBPS: 1000,
		Value: big.NewInt(100),
	}
	call, err := BuildLetsCashBuy(request)
	if err != nil {
		t.Fatal(err)
	}
	want := common.FromHex("0xf890c82b7a5204507d139b7107a2370011749c11a9b37ecc0000000000c875a54357d9c78a2db19004a5fdc76c50f9242aec0000000000000000000000000000000103e8")
	if call.To != DefaultAddressBook().LetsCashRouter || call.Value.Cmp(request.Value) != 0 || string(call.Data) != string(want) {
		t.Fatalf("unexpected compact buy: %#v", call)
	}
	request.MinAmountOut = new(big.Int)
	if _, err := BuildLetsCashBuy(request); err == nil {
		t.Fatal("zero minAmountOut was accepted")
	}
}

func TestQuoteLetsCashChargesInputFee(t *testing.T) {
	token := common.HexToAddress("0x7a5204507d139b7107a2370011749c11a9b37ecc")
	state := V4PoolState{
		PoolKey:      PoolKey{Currency0: common.Address{}, Currency1: token, TickSpacing: 60, Hooks: DefaultAddressBook().LetsCashHook},
		SqrtPriceX96: new(big.Int).Lsh(big.NewInt(1), 96), Tick: 0,
		Ranges: []V4LiquidityRange{{TickLower: -120, TickUpper: 120, Delta: big.NewInt(1_000_000_000)}},
	}
	want, err := QuoteV4ExactInput(state, common.Address{}, big.NewInt(9_500))
	if err != nil {
		t.Fatal(err)
	}
	got, err := QuoteLetsCashV4ExactInput(state, common.Address{}, big.NewInt(10_000), 500)
	if err != nil || got.Cmp(want) != 0 {
		t.Fatalf("got=%v want=%v err=%v", got, want, err)
	}
}

func TestBuildVaroAndVirtualsCalls(t *testing.T) {
	if VaroPoolFeePips != 200 || VaroPoolFeeBPS != 2 {
		t.Fatalf("unexpected Varo fee constants: pips=%d bps=%d", VaroPoolFeePips, VaroPoolFeeBPS)
	}
	pool := common.HexToAddress("0x225ef630877b53d70e1ddb2bd06c53918297fe14")
	token := common.HexToAddress("0xc1a036b7252289b24fc3a6a778b18bd6f4182b06")
	buy, err := BuildVaroBuy(pool, big.NewInt(1), 100, big.NewInt(2))
	if err != nil || buy.To != DefaultAddressBook().VaroRouter || common.Bytes2Hex(buy.Data[:4]) != "a59ac6dd" {
		t.Fatalf("Varo buy=%#v err=%v", buy, err)
	}
	sell, err := BuildVaroSell(pool, token, big.NewInt(2), big.NewInt(1), 100)
	if err != nil || common.Bytes2Hex(sell.Data[:4]) != "b8a9ddeb" {
		t.Fatalf("Varo sell=%#v err=%v", sell, err)
	}
	virtualBuy, err := BuildVirtualsBuy(token, big.NewInt(2), big.NewInt(1), 100, big.NewInt(2))
	if err != nil || virtualBuy.To != DefaultAddressBook().VirtualsRouter || common.Bytes2Hex(virtualBuy.Data[:4]) != "7346be70" {
		t.Fatalf("Virtuals buy=%#v err=%v", virtualBuy, err)
	}
	guardedBuy, err := BuildVirtualsNativeBuy(token, big.NewInt(1), big.NewInt(1), 100, 300, big.NewInt(2))
	if err != nil || common.Bytes2Hex(guardedBuy.Data[:4]) != "7346be70" || new(big.Int).SetBytes(guardedBuy.Data[132:164]).Uint64() != 300 {
		t.Fatalf("Virtuals guarded buy=%#v err=%v", guardedBuy, err)
	}
	if _, err := BuildVirtualsNativeBuy(token, big.NewInt(1), big.NewInt(1), 100, 301, big.NewInt(2)); !errors.Is(err, ErrInvalidBPS) {
		t.Fatalf("Virtuals accepted max fee above 3%%: %v", err)
	}
	virtualSell, err := BuildVirtualsSell(token, big.NewInt(2), big.NewInt(3), big.NewInt(1), 100)
	if err != nil || common.Bytes2Hex(virtualSell.Data[:4]) != "9be8cd61" || new(big.Int).SetBytes(virtualSell.Data[68:100]).Uint64() != 3 || new(big.Int).SetBytes(virtualSell.Data[132:164]).Uint64() != 100 {
		t.Fatalf("Virtuals sell=%#v err=%v", virtualSell, err)
	}
}

func TestBuildVirtualsSellMatchesObservedNativeRouterCalldata(t *testing.T) {
	token := common.HexToAddress("0x222aeb6973866995f733f61c9ab1ed058986efcb")
	amount, ok := new(big.Int).SetString("2206870441674016809105674", 10)
	if !ok {
		t.Fatal("parse observed amount")
	}
	minimum, ok := new(big.Int).SetString("34095369787836044", 10)
	if !ok {
		t.Fatal("parse observed minimum")
	}
	call, err := BuildVirtualsSell(token, amount, big.NewInt(1), minimum, 4_102_444_800)
	if err != nil {
		t.Fatal(err)
	}
	want := "9be8cd61000000000000000000000000222aeb6973866995f733f61c9ab1ed058986efcb00000000000000000000000000000000000000000001d352afb579cce305390a00000000000000000000000000000000000000000000000000000000000000010000000000000000000000000000000000000000000000000079218ee4b0868c00000000000000000000000000000000000000000000000000000000f4865700"
	if common.Bytes2Hex(call.Data) != want {
		t.Fatalf("calldata=%s want=%s", common.Bytes2Hex(call.Data), want)
	}
}

func TestBuildGMGNSwap(t *testing.T) {
	recipient := common.HexToAddress("0x94e90a9d6b3125ef6dd7238c3d5d2231ee1c52e6")
	routes := []GMGNRoute{{
		Kind: GMGNRouteKindUniswapV3, TokenIn: DefaultAddressBook().WETH, TokenOut: DefaultAddressBook().USDG,
		Pool: common.HexToAddress("0x52e65b17fb6e5ba00ed806f37afcd2daa50271ca"), Fee: 100, TickSpacing: 1,
	}}
	call, err := BuildGMGNSwap(routes, recipient, big.NewInt(100), big.NewInt(1), 123, big.NewInt(100))
	if err != nil {
		t.Fatal(err)
	}
	if call.To != DefaultAddressBook().GMGNRouter || common.Bytes2Hex(call.Data[:4]) != "4d819a2a" {
		t.Fatalf("unexpected GMGN call: %#v", call)
	}
	if _, err := BuildGMGNSwap(routes, recipient, big.NewInt(100), new(big.Int), 123, big.NewInt(100)); err == nil {
		t.Fatal("zero GMGN minAmountOut was accepted")
	}
	policy, err := GMGNBuyFeePolicy(routes, 199)
	if err != nil {
		t.Fatal(err)
	}
	total, err := policy.TotalBuyFeeBPS()
	if err != nil || total != 300 {
		t.Fatalf("GMGN total=%d policy=%#v err=%v", total, policy, err)
	}
	unknown := append([]GMGNRoute(nil), routes...)
	unknown[0].Kind = 2
	if _, err := GMGNBuyFeePolicy(unknown, 0); !errors.Is(err, ErrUnverifiedProtocolFee) {
		t.Fatalf("unknown GMGN route accepted: %v", err)
	}

	flapToken := common.HexToAddress("0xdb956b78d9f0e79eb95d6bcc7de877f708087777")
	flapRoutes := []GMGNRoute{
		{Kind: GMGNRouteKindUniswapV3, TokenIn: DefaultAddressBook().USDG, TokenOut: DefaultAddressBook().WETH, Pool: routes[0].Pool, Fee: 500, TickSpacing: 10},
		{Kind: GMGNRouteKindFlapPortal, TokenIn: DefaultAddressBook().WETH, TokenOut: flapToken, Pool: flapToken},
	}
	flapCall, err := BuildGMGNSwap(flapRoutes, recipient, big.NewInt(100), big.NewInt(1), 123, new(big.Int))
	if err != nil || flapCall.Value.Sign() != 0 {
		t.Fatalf("Flap GMGN call=%#v err=%v", flapCall, err)
	}
	flapPolicy, err := GMGNFlapBuyFeePolicy(flapRoutes, 100, 50)
	if err != nil {
		t.Fatal(err)
	}
	if total, totalErr := flapPolicy.TotalBuyFeeBPS(); totalErr != nil || total != 255 {
		t.Fatalf("Flap GMGN fee total=%d policy=%#v err=%v", total, flapPolicy, totalErr)
	}
	if _, err := GMGNBuyFeePolicy(flapRoutes, 50); !errors.Is(err, ErrUnverifiedProtocolFee) {
		t.Fatalf("generic fee policy accepted Flap without its Portal fee: %v", err)
	}
	badFlap := append([]GMGNRoute(nil), flapRoutes...)
	badFlap[1].Fee = 1
	if _, err := BuildGMGNSwap(badFlap, recipient, big.NewInt(100), big.NewInt(1), 123, new(big.Int)); !errors.Is(err, ErrUnverifiedProtocolFee) {
		t.Fatalf("malformed Flap route accepted: %v", err)
	}
	disconnected := append([]GMGNRoute(nil), flapRoutes...)
	disconnected[1].TokenIn = common.HexToAddress("0x1234")
	if _, err := BuildGMGNSwap(disconnected, recipient, big.NewInt(100), big.NewInt(1), 123, new(big.Int)); !errors.Is(err, ErrInvalidPoolKey) {
		t.Fatalf("disconnected GMGN route accepted: %v", err)
	}
	if _, err := BuildGMGNSwap(routes, recipient, big.NewInt(100), big.NewInt(1), 123, big.NewInt(99)); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("mismatched native funding accepted: %v", err)
	}
}

func TestBuildGMGNSwapMatchesObservedThreeHopFlapRoute(t *testing.T) {
	addresses := DefaultAddressBook()
	intermediate := common.HexToAddress("0x4a0e65a3eccec6dbe60ae065f2e7bb85fae35eea")
	flapToken := common.HexToAddress("0x28b931e8dee65d1329edac07cd5a98a0ba367777")
	routes := []GMGNRoute{
		{
			Kind: GMGNRouteKindUniswapV3, TokenIn: addresses.WETH, TokenOut: addresses.USDG,
			Pool: common.HexToAddress("0x52e65b17fb6e5ba00ed806f37afcd2daa50271ca"), Fee: 100, TickSpacing: 1,
		},
		{
			Kind: GMGNRouteKindUniswapV3, TokenIn: addresses.USDG, TokenOut: intermediate,
			Pool: common.HexToAddress("0xc61284332117c3fb23a2a56cceffd07f7af60029"), Fee: 500, TickSpacing: 10,
		},
		{Kind: GMGNRouteKindFlapPortal, TokenIn: intermediate, TokenOut: flapToken, Pool: flapToken},
	}
	amount := new(big.Int)
	if _, ok := amount.SetString("16345785d8a0000", 16); !ok {
		t.Fatal("parse observed amount")
	}
	call, err := BuildGMGNSwap(routes, common.HexToAddress("0x94e90a9d6b3125ef6dd7238c3d5d2231ee1c52e6"), amount, big.NewInt(1), 0xf4865700, amount)
	if err != nil {
		t.Fatal(err)
	}
	if call.To != addresses.GMGNRouter || call.Value.Cmp(amount) != 0 || common.Bytes2Hex(call.Data[:4]) != "4d819a2a" {
		t.Fatalf("unexpected observed-shape GMGN call: %#v", call)
	}
	policy, err := GMGNFlapBuyFeePolicy(routes, 100, 50)
	if err != nil {
		t.Fatal(err)
	}
	if total, totalErr := policy.TotalBuyFeeBPS(); totalErr != nil || total != 256 {
		t.Fatalf("observed three-hop fee total=%d policy=%#v err=%v", total, policy, totalErr)
	}

	withoutSpacing := append([]GMGNRoute(nil), routes...)
	withoutSpacing[1].TickSpacing = 0
	if _, err := BuildGMGNSwap(withoutSpacing, common.HexToAddress("0x94e90a9d6b3125ef6dd7238c3d5d2231ee1c52e6"), amount, big.NewInt(1), 0xf4865700, amount); !errors.Is(err, ErrUnverifiedProtocolFee) {
		t.Fatalf("observed route without tick spacing was accepted: %v", err)
	}
}

func TestBuildFlapSwapAndCurveQuote(t *testing.T) {
	token := common.HexToAddress("0xdb956b78d9f0e79eb95d6bcc7de877f708087777")
	call, err := BuildFlapSwapExactInput(common.Address{}, token, big.NewInt(100), big.NewInt(1), nil, big.NewInt(100))
	if err != nil || call.To != DefaultAddressBook().FlapController || common.Bytes2Hex(call.Data[:4]) != "ef7ec2e7" {
		t.Fatalf("Flap call=%#v err=%v", call, err)
	}
	r := new(big.Int).Mul(big.NewInt(5), flapWAD)
	state := FlapCurveState{
		R: r, H: new(big.Int), K: new(big.Int).Mul(r, big.NewInt(1_000_000_000)),
		CirculatingSupply: new(big.Int), DexSupplyThreshold: new(big.Int).Mul(big.NewInt(800_000_000), flapWAD),
	}
	withoutFee, err := QuoteFlapCurveBuy(state, flapWAD, 0)
	if err != nil {
		t.Fatal(err)
	}
	withFee, err := QuoteFlapCurveBuy(state, flapWAD, FlapBondingProtocolFeeBPS)
	if err != nil || withFee.Sign() <= 0 || withFee.Cmp(withoutFee) >= 0 {
		t.Fatalf("Flap quote withFee=%v withoutFee=%v err=%v", withFee, withoutFee, err)
	}
}

func TestBuildAndQuoteFlapGraduatedV2(t *testing.T) {
	token := common.HexToAddress("0x6c6b6fd36d28715be2d241d36c5521f98e5e7777")
	recipient := common.HexToAddress("0x94e90a9d6b3125ef6dd7238c3d5d2231ee1c52e6")
	buy, err := BuildFlapGraduatedV2Buy(token, recipient, big.NewInt(1), 100, big.NewInt(10))
	if err != nil || buy.To != DefaultAddressBook().UniswapV2Router || buy.Value.Cmp(big.NewInt(10)) != 0 || common.Bytes2Hex(buy.Data[:4]) != "b6f9de95" {
		t.Fatalf("graduated buy=%#v err=%v", buy, err)
	}
	sell, err := BuildFlapGraduatedV2Sell(token, recipient, big.NewInt(10), big.NewInt(1), 100)
	if err != nil || sell.To != DefaultAddressBook().UniswapV2Router || sell.Value.Sign() != 0 || common.Bytes2Hex(sell.Data[:4]) != "791ac947" {
		t.Fatalf("graduated sell=%#v err=%v", sell, err)
	}
	buyOut, err := QuoteFlapGraduatedV2Buy(V2Reserves{ReserveIn: big.NewInt(1_000_000), ReserveOut: big.NewInt(2_000_000)}, big.NewInt(10_000), 200)
	if err != nil || buyOut.Sign() <= 0 {
		t.Fatalf("graduated buy quote=%v err=%v", buyOut, err)
	}
	gross, err := QuoteV2ExactInput(V2Reserves{ReserveIn: big.NewInt(1_000_000), ReserveOut: big.NewInt(2_000_000)}, big.NewInt(10_000), FlapGraduatedV2FeeBPS)
	if err != nil || buyOut.Cmp(gross) >= 0 {
		t.Fatalf("buy tax was not applied: net=%v gross=%v err=%v", buyOut, gross, err)
	}
	sellOut, err := QuoteFlapGraduatedV2Sell(V2Reserves{ReserveIn: big.NewInt(2_000_000), ReserveOut: big.NewInt(1_000_000)}, big.NewInt(10_000), 200)
	if err != nil || sellOut.Sign() <= 0 {
		t.Fatalf("graduated sell quote=%v err=%v", sellOut, err)
	}
}

func TestVirtualsAntiSniperLinearFee(t *testing.T) {
	for _, test := range []struct {
		timestamp uint64
		taxType   uint8
		want      uint32
	}{{1_000, 1, 9_900}, {1_030, 1, 4_900}, {1_060, 1, 0}, {1_000, 3, 0}} {
		got, err := VirtualsAntiSniperBuyFeeBPS(9_900, test.taxType, 1_000, test.timestamp)
		if err != nil || got != test.want {
			t.Fatalf("type=%d timestamp=%d got=%d want=%d err=%v", test.taxType, test.timestamp, got, test.want, err)
		}
	}
	for _, test := range []struct {
		timestamp uint64
		taxType   uint8
		want      uint32
	}{{1_000, 3, 9_900}, {3_940, 3, 4_900}, {6_880, 3, 0}, {1_000, 2, 0}, {1_000, 4, 9_900}} {
		got, err := VirtualsAntiSniperSellFeeBPS(9_900, test.taxType, 1_000, test.timestamp)
		if err != nil || got != test.want {
			t.Fatalf("sell type=%d timestamp=%d got=%d want=%d err=%v", test.taxType, test.timestamp, got, test.want, err)
		}
	}
}

func TestQuoteVirtualsNativeBuyMatchesTwoHopMath(t *testing.T) {
	native := V2Reserves{ReserveIn: big.NewInt(1_000_000), ReserveOut: big.NewInt(2_000_000)}
	bonding := VirtualsBondingState{
		TokenReserve: big.NewInt(9_000_000), VirtualReserve: big.NewInt(3_000_000),
		K: new(big.Int).Mul(big.NewInt(9_000_000), big.NewInt(3_000_000)),
	}
	intermediate, output, err := QuoteVirtualsNativeBuy(native, bonding, big.NewInt(10_000), 100, 200)
	if err != nil {
		t.Fatal(err)
	}
	wantIntermediate, err := QuoteV2ExactInput(native, big.NewInt(10_000), VirtualsV2PoolFeeBPS)
	if err != nil {
		t.Fatal(err)
	}
	wantOutput, err := QuoteVirtualsBondingBuy(bonding, wantIntermediate, 100, 200)
	if err != nil {
		t.Fatal(err)
	}
	if intermediate.Cmp(wantIntermediate) != 0 || output.Cmp(wantOutput) != 0 || output.Sign() <= 0 {
		t.Fatalf("intermediate=%v want=%v output=%v want=%v", intermediate, wantIntermediate, output, wantOutput)
	}
}

func TestQuoteVirtualsBondingBuyRejectsUnprovenOrExcessiveTax(t *testing.T) {
	state := VirtualsBondingState{TokenReserve: big.NewInt(9), VirtualReserve: big.NewInt(3), K: big.NewInt(27)}
	if _, err := QuoteVirtualsBondingBuy(state, big.NewInt(1), 100, 9_900); !errors.Is(err, ErrInvalidBPS) {
		t.Fatalf("100%% tax accepted: %v", err)
	}
	if _, err := QuoteV2ExactInput(V2Reserves{}, big.NewInt(1), 30); err == nil {
		t.Fatal("missing reserves accepted")
	}
}

func TestQuoteVirtualsBondingBuyRoundsTaxComponentsLikeFRouter(t *testing.T) {
	state := VirtualsBondingState{TokenReserve: big.NewInt(10_000), VirtualReserve: big.NewInt(10_000), K: big.NewInt(100_000_000)}
	got, err := QuoteVirtualsBondingBuy(state, big.NewInt(50), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	// Each 1% component rounds to zero independently, so all 50 units reach
	// the invariant. Combining them before rounding would incorrectly use 49.
	wantReserve := new(big.Int).Div(new(big.Int).Set(state.K), big.NewInt(10_050))
	want := new(big.Int).Sub(state.TokenReserve, wantReserve)
	if got.Cmp(want) != 0 {
		t.Fatalf("output=%v want=%v", got, want)
	}
}

func TestQuoteVirtualsNativeSellMatchesTwoHopMathAndTaxCap(t *testing.T) {
	bonding := VirtualsBondingState{
		TokenReserve: big.NewInt(9_000_000), VirtualReserve: big.NewInt(3_000_000),
		K: new(big.Int).Mul(big.NewInt(9_000_000), big.NewInt(3_000_000)),
	}
	native := V2Reserves{ReserveIn: big.NewInt(2_000_000), ReserveOut: big.NewInt(1_000_000)}
	intermediate, output, err := QuoteVirtualsNativeSell(bonding, native, big.NewInt(10_000), 100, 200)
	if err != nil {
		t.Fatal(err)
	}
	wantIntermediate, err := QuoteVirtualsBondingSell(bonding, big.NewInt(10_000), 100, 200)
	if err != nil {
		t.Fatal(err)
	}
	wantOutput, err := QuoteV2ExactInput(native, wantIntermediate, VirtualsV2PoolFeeBPS)
	if err != nil {
		t.Fatal(err)
	}
	if intermediate.Cmp(wantIntermediate) != 0 || output.Cmp(wantOutput) != 0 || output.Sign() <= 0 {
		t.Fatalf("intermediate=%v want=%v output=%v want=%v", intermediate, wantIntermediate, output, wantOutput)
	}
	// FRouter caps combined sell tax at 99%, so high sell tax remains quoteable
	// instead of being rejected by the buy-side 3% policy.
	if capped, capErr := QuoteVirtualsBondingSell(bonding, big.NewInt(10_000), 100, 9_900); capErr != nil || capped.Sign() <= 0 {
		t.Fatalf("capped sell output=%v err=%v", capped, capErr)
	}
}
