package rbhtrade

import (
	"bytes"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func encodeDopplerInitData(t testing.TB, value dopplerInitDataABI) []byte {
	t.Helper()
	data, err := dopplerInitDataArgs.Pack(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDecodeDopplerInitData(t *testing.T) {
	hook := common.HexToAddress("0x44")
	beneficiary := common.HexToAddress("0x55")
	data := encodeDopplerInitData(t, dopplerInitDataABI{
		Fee: big.NewInt(3_000), TickSpacing: big.NewInt(8), FarTick: big.NewInt(200_000),
		Curves:        []dopplerCurveABI{{TickLower: big.NewInt(0), TickUpper: big.NewInt(240_000), NumPositions: 10, Shares: big.NewInt(1_000_000_000_000_000_000)}},
		Beneficiaries: []dopplerBeneficiaryABI{{Beneficiary: beneficiary, Shares: big.NewInt(50_000_000_000_000_000)}},
		DopplerHook:   hook, OnInitializationDopplerHookData: []byte{1, 2}, GraduationDopplerHookData: []byte{3, 4},
	})
	decoded, err := DecodeDopplerInitData(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Fee != 3_000 || decoded.TickSpacing != 8 || decoded.FarTick != 200_000 || decoded.DopplerHook != hook ||
		len(decoded.Curves) != 1 || decoded.Curves[0].TickLower != 0 || decoded.Curves[0].TickUpper != 240_000 || decoded.Curves[0].NumPositions != 10 || decoded.Curves[0].Shares.Cmp(big.NewInt(1_000_000_000_000_000_000)) != 0 ||
		len(decoded.Beneficiaries) != 1 || decoded.Beneficiaries[0].Beneficiary != beneficiary || decoded.Beneficiaries[0].Shares.Cmp(big.NewInt(50_000_000_000_000_000)) != 0 ||
		!bytes.Equal(decoded.OnInitializationDopplerHookData, []byte{1, 2}) || !bytes.Equal(decoded.GraduationDopplerHookData, []byte{3, 4}) {
		t.Fatalf("unexpected decoded data: %#v", decoded)
	}
}

func TestDecodeDopplerInitDataAllowsZeroStaticFee(t *testing.T) {
	data := encodeDopplerInitData(t, dopplerInitDataABI{
		Fee: big.NewInt(0), TickSpacing: big.NewInt(8), FarTick: big.NewInt(1),
		Curves: []dopplerCurveABI{{TickLower: big.NewInt(0), TickUpper: big.NewInt(8), NumPositions: 1, Shares: big.NewInt(1)}},
	})
	decoded, err := DecodeDopplerInitData(data)
	if err != nil || decoded.Fee != 0 {
		t.Fatalf("decoded=%#v err=%v", decoded, err)
	}
}

func TestDecodeDopplerInitDataRejectsInvalidFee(t *testing.T) {
	data := encodeDopplerInitData(t, dopplerInitDataABI{
		Fee: big.NewInt(100_001), TickSpacing: big.NewInt(8), FarTick: big.NewInt(1),
		Curves: []dopplerCurveABI{{TickLower: big.NewInt(0), TickUpper: big.NewInt(8), NumPositions: 1, Shares: big.NewInt(1)}},
	})
	if _, err := DecodeDopplerInitData(data); err == nil {
		t.Fatal("fee above the initializer limit was accepted")
	}
}

func TestDecodeRehypeInitDataAndFeeSchedule(t *testing.T) {
	numeraire := common.HexToAddress("0x11")
	integrator := common.HexToAddress("0x22")
	encoded, err := rehypeInitDataArgs.Pack(rehypeInitDataABI{
		Numeraire: numeraire, BuybackDst: common.HexToAddress("0x33"),
		StartFee: big.NewInt(800_000), EndFee: big.NewInt(1_000), DurationSeconds: 100, StartingTime: 0,
		Distribution:     rehypeFeeDistributionABI{AssetToLP: 1_000_000_000_000_000_000, NumeraireToLP: 1_000_000_000_000_000_000},
		FeeBeneficiaries: []dopplerBeneficiaryABI{{Beneficiary: common.HexToAddress("0x44"), Shares: big.NewInt(1)}},
		Integrator:       rehypeIntegratorConfigABI{Integrator: integrator, FeeShare: big.NewInt(10_000), AssetToNumeraireRatio: 1, NumeraireToAssetRatio: 2, AutomaticPayout: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeRehypeInitData(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.FormatVersion != 2 || decoded.FeeDenominator != 1_000_000 || decoded.Numeraire != numeraire || decoded.StartFeePips != 800_000 || decoded.EndFeePips != 1_000 || decoded.DurationSeconds != 100 || decoded.Integrator.Integrator != integrator || decoded.Integrator.FeeSharePips != 10_000 || len(decoded.FeeBeneficiaries) != 1 {
		t.Fatalf("unexpected decoded data: %#v", decoded)
	}
	for _, test := range []struct {
		at   uint64
		want uint32
	}{{at: 999, want: 800_000}, {at: 1_000, want: 800_000}, {at: 1_050, want: 400_500}, {at: 1_100, want: 1_000}, {at: 2_000, want: 1_000}} {
		got, feeErr := RehypeHookFeePips(decoded, 1_000, test.at)
		if feeErr != nil || got != test.want {
			t.Fatalf("fee at %d = %d, want %d, err=%v", test.at, got, test.want, feeErr)
		}
	}
}

func TestDecodeLegacyRehypeInitData(t *testing.T) {
	numeraire := common.HexToAddress("0x11")
	encoded, err := rehypeLegacyInitDataArgs.Pack(rehypeLegacyInitDataABI{
		Numeraire: numeraire, BuybackDst: common.HexToAddress("0x22"),
		StartFee: big.NewInt(800_000), EndFee: big.NewInt(8_000), DurationSeconds: 100,
		Distribution: rehypeLegacyFeeDistributionABI{
			AssetToAssetBuyback: new(big.Int), AssetToNumeraireBuyback: new(big.Int), AssetToBeneficiary: new(big.Int), AssetToLP: big.NewInt(1_000_000_000_000_000_000),
			NumeraireToAssetBuyback: new(big.Int), NumeraireToNumeraireBuyback: new(big.Int), NumeraireToBeneficiary: new(big.Int), NumeraireToLP: big.NewInt(1_000_000_000_000_000_000),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeRehypeInitData(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.FormatVersion != 1 || decoded.FeeDenominator != 800_000 || decoded.Numeraire != numeraire || decoded.StartFeePips != 800_000 || decoded.EndFeePips != 8_000 || decoded.DurationSeconds != 100 || decoded.Distribution.AssetToLP != 1_000_000_000_000_000_000 {
		t.Fatalf("unexpected legacy decoded data: %#v", decoded)
	}
	fee, err := RehypeHookFeePips(decoded, 1_000, 1_001)
	if err != nil || fee != 792_080 {
		t.Fatalf("fee=%d err=%v", fee, err)
	}
}

func TestDecodeRehypeInitDataRejectsDescendingZeroDuration(t *testing.T) {
	encoded, err := rehypeInitDataArgs.Pack(rehypeInitDataABI{
		StartFee: big.NewInt(2), EndFee: big.NewInt(1), Integrator: rehypeIntegratorConfigABI{FeeShare: new(big.Int)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeRehypeInitData(encoded); err == nil {
		t.Fatal("descending zero-duration fee schedule was accepted")
	}
}
