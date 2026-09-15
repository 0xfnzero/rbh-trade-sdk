package rbhtrade

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestQuoteAndStateViewBuilders(t *testing.T) {
	token := common.HexToAddress("0x10")
	key := PoolKey{Currency0: common.Address{}, Currency1: token, Fee: 3000, TickSpacing: 60}
	quoteCall, err := BuildV4QuoteExactInputSingle(QuoteExactInputRequest{PoolKey: key, CurrencyIn: common.Address{}, AmountIn: big.NewInt(123)})
	if err != nil {
		t.Fatal(err)
	}
	if quoteCall.To != DefaultAddressBook().V4Quoter || len(quoteCall.Data) < 4 {
		t.Fatalf("unexpected quote call: %#v", quoteCall)
	}
	id, err := PoolID(key)
	if err != nil {
		t.Fatal(err)
	}
	stateCall, err := BuildStateViewGetSlot0(id)
	if err != nil {
		t.Fatal(err)
	}
	if stateCall.To != DefaultAddressBook().StateView || len(stateCall.Data) != 36 {
		t.Fatalf("unexpected StateView call: %#v", stateCall)
	}
	o1Call, err := BuildO1HookPoolConfig(id)
	if err != nil || o1Call.To != DefaultAddressBook().O1Hook || len(o1Call.Data) != 36 {
		t.Fatalf("unexpected o1 poolConfig call: %#v, %v", o1Call, err)
	}
}

func TestDecodeO1HookPoolConfig(t *testing.T) {
	creator := common.HexToAddress("0x1000000000000000000000000000000000000001")
	recipient := common.HexToAddress("0x2000000000000000000000000000000000000002")
	data, err := o1HookReadABI.Methods["poolConfig"].Outputs.Pack(true, true, creator, recipient, uint16(100), uint16(9_900), uint32(120), big.NewInt(1_000))
	if err != nil {
		t.Fatal(err)
	}
	config, err := DecodeO1HookPoolConfig(data)
	if err != nil || !config.Initialized || !config.TokenIsCurrency0 || config.CurrentCreator != creator || config.CreatorFeeRecipient != recipient || config.FeeSchedule.LaunchTime != 1_000 {
		t.Fatalf("o1 config=%#v err=%v", config, err)
	}
	if _, err := DecodeO1HookPoolConfig(data[:32]); err == nil {
		t.Fatal("short o1 config response was accepted")
	}
}

func TestO1FactoryFeeConfigCallsAndDecode(t *testing.T) {
	calls, err := BuildO1FactoryFeeConfigCalls()
	if err != nil {
		t.Fatal(err)
	}
	methods := [...]string{"baseFeeBps", "antiSnipeStartTotalBps", "antiSnipeWindowSeconds"}
	for index, method := range methods {
		if calls[index].To != DefaultAddressBook().O1Factory || calls[index].Value.Sign() != 0 || len(calls[index].Data) != 4 {
			t.Fatalf("unexpected %s call: %#v", method, calls[index])
		}
		if string(calls[index].Data) != string(o1FactoryFeeReadABI.Methods[method].ID) {
			t.Fatalf("unexpected %s selector: %x", method, calls[index].Data)
		}
	}
	base, err := o1FactoryFeeReadABI.Methods[methods[0]].Outputs.Pack(uint16(100))
	if err != nil {
		t.Fatal(err)
	}
	start, err := o1FactoryFeeReadABI.Methods[methods[1]].Outputs.Pack(uint16(9_900))
	if err != nil {
		t.Fatal(err)
	}
	window, err := o1FactoryFeeReadABI.Methods[methods[2]].Outputs.Pack(uint32(120))
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := DecodeO1FactoryFeeConfig([3][]byte{base, start, window})
	if err != nil {
		t.Fatal(err)
	}
	if schedule.BaseFeeBPS != 100 || schedule.AntiSnipeStartTotalBPS != 9_900 || schedule.AntiSnipeWindowSeconds != 120 || schedule.LaunchTime != 0 {
		t.Fatalf("unexpected o1 factory schedule: %#v", schedule)
	}
	if _, err := DecodeO1FactoryFeeConfig([3][]byte{base[:1], start, window}); err == nil {
		t.Fatal("malformed o1 factory response was accepted")
	}
}

func TestLaunchpadTokenFeeReaders(t *testing.T) {
	token := common.HexToAddress("0xc1a070ecc35db3ce4d71f78056321dca9c5cfa2a")
	venue := common.HexToAddress("0xeb71fb3c1dc0ba9419ffe1c7a35395a6c3021d69")
	quote := DefaultAddressBook().WETH
	varoCall, err := BuildVaroTokenFeeCall(token)
	if err != nil || varoCall.To != DefaultAddressBook().VaroLaunchpad || len(varoCall.Data) != 36 || common.Bytes2Hex(varoCall.Data[:4]) != "40e9abcc" {
		t.Fatalf("Varo fee call=%#v err=%v", varoCall, err)
	}
	varoData := make([]byte, 13*32)
	putAddressWord(varoData, 0, token)
	putAddressWord(varoData, 3*32, venue)
	putUint64Word(varoData, 9*32, 200)
	putAddressWord(varoData, 10*32, quote)
	varoFee, err := DecodeVaroTokenFee(varoData, token, venue, quote)
	if err != nil || varoFee.ProtocolFeeBPS != 200 {
		t.Fatalf("Varo fee=%#v err=%v", varoFee, err)
	}
	putUint64Word(varoData, 9*32, 3_001)
	if _, err := DecodeVaroTokenFee(varoData, token, venue, quote); err == nil {
		t.Fatal("Varo fee above the contract maximum was accepted")
	}

	flapCalls, err := BuildFlapTokenTaxCalls(token)
	if err != nil || flapCalls[0].To != token || common.Bytes2Hex(flapCalls[0].Data) != "691f224f" || common.Bytes2Hex(flapCalls[1].Data) != "24024efd" {
		t.Fatalf("Flap calls=%#v err=%v", flapCalls, err)
	}
	word := func(value uint64) []byte {
		data := make([]byte, 32)
		putUint64Word(data, 0, value)
		return data
	}
	flapTax, err := DecodeFlapTokenTax([2][]byte{word(100), word(250)})
	if err != nil || flapTax.BuyTaxBPS != 100 || flapTax.SellTaxBPS != 250 {
		t.Fatalf("Flap tax=%#v err=%v", flapTax, err)
	}
	if _, err := DecodeFlapTokenTax([2][]byte{word(uint64(protocolFeeBPSBase) + 1), word(0)}); !errors.Is(err, ErrInvalidBPS) {
		t.Fatalf("invalid Flap tax error=%v", err)
	}

	virtualCalls, err := BuildVirtualsTokenTaxCalls(token, venue)
	if err != nil || virtualCalls[0].To != DefaultAddressBook().VirtualsLaunchpad || common.Bytes2Hex(virtualCalls[0].Data[:4]) != "3aa012b4" || common.Bytes2Hex(virtualCalls[1].Data) != "70e6e182" || common.Bytes2Hex(virtualCalls[2].Data) != "78e97925" {
		t.Fatalf("Virtuals calls=%#v err=%v", virtualCalls, err)
	}
	schedule, err := DecodeVirtualsTokenTaxSchedule([3][]byte{word(1), word(1_234), word(1_000)})
	if err != nil || schedule.AntiSniperTaxType != 1 || schedule.TaxStartTime != 1_234 {
		t.Fatalf("Virtuals schedule=%#v err=%v", schedule, err)
	}
	schedule, err = DecodeVirtualsTokenTaxSchedule([3][]byte{word(5), nil, word(2_000)})
	if err != nil || schedule.TaxStartTime != 2_000 {
		t.Fatalf("Virtuals fallback schedule=%#v err=%v", schedule, err)
	}
	schedule, err = DecodeVirtualsTokenTaxSchedule([3][]byte{word(5), word(0), word(3_000)})
	if err != nil || schedule.TaxStartTime != 3_000 {
		t.Fatalf("Virtuals zero-value fallback schedule=%#v err=%v", schedule, err)
	}
	if _, err := DecodeVirtualsTokenTaxSchedule([3][]byte{word(5), {1}, word(4_000)}); err == nil {
		t.Fatal("malformed non-empty Virtuals taxStartTime response used the fallback")
	}
}

func TestDecodeVaroTokenFeeMainnetFixture(t *testing.T) {
	token := common.HexToAddress("0xc1a070ecc35db3ce4d71f78056321dca9c5cfa2a")
	venue := common.HexToAddress("0xeb71fb3c1dc0ba9419ffe1c7a35395a6c3021d69")
	data := common.FromHex("0x" + strings.Join([]string{
		"000000000000000000000000c1a070ecc35db3ce4d71f78056321dca9c5cfa2a",
		"000000000000000000000000633eda19fb1b269fb2fa5e78547590514eae809a",
		"000000000000000000000000b484526906b9512fc055ffde71c64c2567b9edbb",
		"000000000000000000000000eb71fb3c1dc0ba9419ffe1c7a35395a6c3021d69",
		"000000000000000000000000000000000000000000000000000000000011a7b4",
		"00000000000000000000000000000000000000000052b7d2dcc80cd2e3fff687",
		"0000000000000000000000000000000000000000000000000000000000026d18",
		"0000000000000000000000000000000000000b1272b73d93234c72c07ade2b70",
		"000000000000000000000000000000000000000000000000acbc73f60275a8be",
		"00000000000000000000000000000000000000000000000000000000000007d0",
		"0000000000000000000000000bd7d308f8e1639fab988df18a8011f41eacad73",
		"fffffffffffffffffffffffffffffffffffffffffffffffffffffffffff27660",
		"0000000000000000000000000000000000000000000000000000000000026d18",
	}, ""))
	fee, err := DecodeVaroTokenFee(data, token, venue, DefaultAddressBook().WETH)
	if err != nil || fee.ProtocolFeeBPS != 2_000 {
		t.Fatalf("mainnet Varo fee=%#v err=%v", fee, err)
	}
}

func TestDecodeStandardMinimalProxyImplementation(t *testing.T) {
	implementation := common.HexToAddress("0x7777c8743c88b3aff3cf262135bef2c8b2e83333")
	runtime := append(append(append([]byte(nil), standardMinimalProxyRuntimeHead...), implementation.Bytes()...), standardMinimalProxyRuntimeTail...)
	got, err := DecodeStandardMinimalProxyImplementation(runtime)
	if err != nil || got != implementation {
		t.Fatalf("implementation=%s err=%v", got, err)
	}
	if _, err := DecodeStandardMinimalProxyImplementation(runtime[:len(runtime)-1]); err == nil {
		t.Fatal("truncated minimal proxy runtime was accepted")
	}
}

func TestDecodeQuoteAndSlot0(t *testing.T) {
	quoteData, err := v4QuoterABI.Methods["quoteExactInputSingle"].Outputs.Pack(big.NewInt(100), big.NewInt(50_000))
	if err != nil {
		t.Fatal(err)
	}
	quote, err := DecodeV4QuoteExactInputSingle(quoteData)
	if err != nil || quote.AmountOut.Uint64() != 100 || quote.GasEstimate.Uint64() != 50_000 {
		t.Fatalf("quote=%#v err=%v", quote, err)
	}
	slotData, err := stateViewABI.Methods["getSlot0"].Outputs.Pack(big.NewInt(1).Lsh(big.NewInt(1), 96), big.NewInt(-10), big.NewInt(2), big.NewInt(3000))
	if err != nil {
		t.Fatal(err)
	}
	slot, err := DecodeStateViewSlot0(slotData)
	if err != nil || slot.Tick != -10 || slot.LPFee != 3000 {
		t.Fatalf("slot=%#v err=%v", slot, err)
	}
}

func TestV3PoolDiscoveryCalls(t *testing.T) {
	tokenA := common.HexToAddress("0x10")
	tokenB := common.HexToAddress("0x20")
	pool := common.HexToAddress("0x30")
	call, err := BuildV3FactoryGetPool(tokenA, tokenB, 500)
	if err != nil {
		t.Fatal(err)
	}
	if call.To != DefaultAddressBook().V3Factory || call.Value.Sign() != 0 {
		t.Fatalf("unexpected getPool call: %#v", call)
	}
	encodedPool, err := v3FactoryABI.Methods["getPool"].Outputs.Pack(pool)
	if err != nil {
		t.Fatal(err)
	}
	decodedPool, err := DecodeV3FactoryGetPool(encodedPool)
	if err != nil || decodedPool != pool {
		t.Fatalf("decoded pool = %s, err = %v", decodedPool, err)
	}
	liquidityCall, err := BuildV3PoolLiquidity(pool)
	if err != nil {
		t.Fatal(err)
	}
	if liquidityCall.To != pool || liquidityCall.Value.Sign() != 0 {
		t.Fatalf("unexpected liquidity call: %#v", liquidityCall)
	}
	encodedLiquidity, err := v3PoolABI.Methods["liquidity"].Outputs.Pack(big.NewInt(123))
	if err != nil {
		t.Fatal(err)
	}
	liquidity, err := DecodeV3PoolLiquidity(encodedLiquidity)
	if err != nil || liquidity.Int64() != 123 {
		t.Fatalf("decoded liquidity = %v, err = %v", liquidity, err)
	}
}

func TestV3QuoteExactInputSingleBuilderAndDecode(t *testing.T) {
	tokenIn := common.HexToAddress("0x10")
	tokenOut := common.HexToAddress("0x20")
	call, err := BuildV3QuoteExactInputSingle(V3QuoteExactInputSingleRequest{
		TokenIn: tokenIn, TokenOut: tokenOut, Fee: 500, AmountIn: big.NewInt(1_000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if call.To != DefaultAddressBook().V3Quoter || call.Value.Sign() != 0 || len(call.Data) != 4+5*32 {
		t.Fatalf("unexpected V3 quote call: %#v", call)
	}
	encoded, err := v3QuoterABI.Methods["quoteExactInputSingle"].Outputs.Pack(
		big.NewInt(900), big.NewInt(1).Lsh(big.NewInt(1), 96), uint32(2), big.NewInt(75_000),
	)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := DecodeV3QuoteExactInputSingle(encoded)
	if err != nil || quote.AmountOut.Int64() != 900 || quote.InitializedTicksCrossed != 2 || quote.GasEstimate.Int64() != 75_000 {
		t.Fatalf("decoded V3 quote = %#v, error = %v", quote, err)
	}
	if _, err := DecodeV3QuoteExactInputSingle(encoded[:32]); err == nil {
		t.Fatal("short V3 quote response was accepted")
	}
	if _, err := BuildV3QuoteExactInputSingle(V3QuoteExactInputSingleRequest{TokenIn: tokenIn, TokenOut: tokenOut, Fee: 500}); err == nil {
		t.Fatal("missing V3 quote amount was accepted")
	}
}
