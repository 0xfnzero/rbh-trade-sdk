package rbhtrade

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

const maxDopplerLPFee = uint32(100_000)
const maxRehypeSwapFee = uint32(800_000)
const legacyRehypeFeeDenominator = uint32(800_000)
const rehypeFeeDenominator = uint32(1_000_000)

type dopplerCurveABI struct {
	TickLower    *big.Int `abi:"tickLower"`
	TickUpper    *big.Int `abi:"tickUpper"`
	NumPositions uint16   `abi:"numPositions"`
	Shares       *big.Int `abi:"shares"`
}

type dopplerBeneficiaryABI struct {
	Beneficiary common.Address `abi:"beneficiary"`
	Shares      *big.Int       `abi:"shares"`
}

type dopplerInitDataABI struct {
	Fee                             *big.Int                `abi:"fee"`
	TickSpacing                     *big.Int                `abi:"tickSpacing"`
	FarTick                         *big.Int                `abi:"farTick"`
	Curves                          []dopplerCurveABI       `abi:"curves"`
	Beneficiaries                   []dopplerBeneficiaryABI `abi:"beneficiaries"`
	DopplerHook                     common.Address          `abi:"dopplerHook"`
	OnInitializationDopplerHookData []byte                  `abi:"onInitializationDopplerHookCalldata"`
	GraduationDopplerHookData       []byte                  `abi:"graduationDopplerHookCalldata"`
}

var dopplerInitDataArgs = mustDopplerInitDataArgs()

type rehypeFeeDistributionABI struct {
	AssetToAssetBuyback         uint64 `abi:"assetFeesToAssetBuybackWad"`
	AssetToNumeraireBuyback     uint64 `abi:"assetFeesToNumeraireBuybackWad"`
	AssetToBeneficiary          uint64 `abi:"assetFeesToBeneficiaryWad"`
	AssetToLP                   uint64 `abi:"assetFeesToLpWad"`
	NumeraireToAssetBuyback     uint64 `abi:"numeraireFeesToAssetBuybackWad"`
	NumeraireToNumeraireBuyback uint64 `abi:"numeraireFeesToNumeraireBuybackWad"`
	NumeraireToBeneficiary      uint64 `abi:"numeraireFeesToBeneficiaryWad"`
	NumeraireToLP               uint64 `abi:"numeraireFeesToLpWad"`
}

type rehypeIntegratorConfigABI struct {
	Integrator            common.Address `abi:"integrator"`
	FeeShare              *big.Int       `abi:"feeShare"`
	AssetToNumeraireRatio uint32         `abi:"assetFeesToNumeraireRatio"`
	NumeraireToAssetRatio uint32         `abi:"numeraireFeesToAssetRatio"`
	AutomaticPayout       bool           `abi:"automaticPayout"`
}

type rehypeInitDataABI struct {
	Numeraire        common.Address            `abi:"numeraire"`
	BuybackDst       common.Address            `abi:"buybackDst"`
	StartFee         *big.Int                  `abi:"startFee"`
	EndFee           *big.Int                  `abi:"endFee"`
	DurationSeconds  uint32                    `abi:"durationSeconds"`
	StartingTime     uint32                    `abi:"startingTime"`
	FeeRoutingMode   uint8                     `abi:"feeRoutingMode"`
	Distribution     rehypeFeeDistributionABI  `abi:"feeDistributionInfo"`
	FeeBeneficiaries []dopplerBeneficiaryABI   `abi:"feeBeneficiaries"`
	Integrator       rehypeIntegratorConfigABI `abi:"integratorConfig"`
}

var rehypeInitDataArgs = mustRehypeInitDataArgs()

type rehypeLegacyFeeDistributionABI struct {
	AssetToAssetBuyback         *big.Int `abi:"assetFeesToAssetBuybackWad"`
	AssetToNumeraireBuyback     *big.Int `abi:"assetFeesToNumeraireBuybackWad"`
	AssetToBeneficiary          *big.Int `abi:"assetFeesToBeneficiaryWad"`
	AssetToLP                   *big.Int `abi:"assetFeesToLpWad"`
	NumeraireToAssetBuyback     *big.Int `abi:"numeraireFeesToAssetBuybackWad"`
	NumeraireToNumeraireBuyback *big.Int `abi:"numeraireFeesToNumeraireBuybackWad"`
	NumeraireToBeneficiary      *big.Int `abi:"numeraireFeesToBeneficiaryWad"`
	NumeraireToLP               *big.Int `abi:"numeraireFeesToLpWad"`
}

type rehypeLegacyInitDataABI struct {
	Numeraire       common.Address                 `abi:"numeraire"`
	BuybackDst      common.Address                 `abi:"buybackDst"`
	StartFee        *big.Int                       `abi:"startFee"`
	EndFee          *big.Int                       `abi:"endFee"`
	DurationSeconds uint32                         `abi:"durationSeconds"`
	StartingTime    uint32                         `abi:"startingTime"`
	FeeRoutingMode  uint8                          `abi:"feeRoutingMode"`
	Distribution    rehypeLegacyFeeDistributionABI `abi:"feeDistributionInfo"`
}

var rehypeLegacyInitDataArgs = mustRehypeLegacyInitDataArgs()

func mustDopplerInitDataArgs() abi.Arguments {
	typ, err := abi.NewType("tuple", "InitData", []abi.ArgumentMarshaling{
		{Name: "fee", Type: "uint24"},
		{Name: "tickSpacing", Type: "int24"},
		{Name: "farTick", Type: "int24"},
		{Name: "curves", Type: "tuple[]", Components: []abi.ArgumentMarshaling{
			{Name: "tickLower", Type: "int24"}, {Name: "tickUpper", Type: "int24"},
			{Name: "numPositions", Type: "uint16"}, {Name: "shares", Type: "uint256"},
		}},
		{Name: "beneficiaries", Type: "tuple[]", Components: []abi.ArgumentMarshaling{
			{Name: "beneficiary", Type: "address"}, {Name: "shares", Type: "uint96"},
		}},
		{Name: "dopplerHook", Type: "address"},
		{Name: "onInitializationDopplerHookCalldata", Type: "bytes"},
		{Name: "graduationDopplerHookCalldata", Type: "bytes"},
	})
	if err != nil {
		panic(err)
	}
	return abi.Arguments{{Type: typ}}
}

func mustRehypeInitDataArgs() abi.Arguments {
	typ, err := abi.NewType("tuple", "InitData", []abi.ArgumentMarshaling{
		{Name: "numeraire", Type: "address"}, {Name: "buybackDst", Type: "address"},
		{Name: "startFee", Type: "uint24"}, {Name: "endFee", Type: "uint24"},
		{Name: "durationSeconds", Type: "uint32"}, {Name: "startingTime", Type: "uint32"},
		{Name: "feeRoutingMode", Type: "uint8"},
		{Name: "feeDistributionInfo", Type: "tuple", Components: []abi.ArgumentMarshaling{
			{Name: "assetFeesToAssetBuybackWad", Type: "uint64"}, {Name: "assetFeesToNumeraireBuybackWad", Type: "uint64"},
			{Name: "assetFeesToBeneficiaryWad", Type: "uint64"}, {Name: "assetFeesToLpWad", Type: "uint64"},
			{Name: "numeraireFeesToAssetBuybackWad", Type: "uint64"}, {Name: "numeraireFeesToNumeraireBuybackWad", Type: "uint64"},
			{Name: "numeraireFeesToBeneficiaryWad", Type: "uint64"}, {Name: "numeraireFeesToLpWad", Type: "uint64"},
		}},
		{Name: "feeBeneficiaries", Type: "tuple[]", Components: []abi.ArgumentMarshaling{
			{Name: "beneficiary", Type: "address"}, {Name: "shares", Type: "uint96"},
		}},
		{Name: "integratorConfig", Type: "tuple", Components: []abi.ArgumentMarshaling{
			{Name: "integrator", Type: "address"}, {Name: "feeShare", Type: "uint24"},
			{Name: "assetFeesToNumeraireRatio", Type: "uint32"}, {Name: "numeraireFeesToAssetRatio", Type: "uint32"},
			{Name: "automaticPayout", Type: "bool"},
		}},
	})
	if err != nil {
		panic(err)
	}
	return abi.Arguments{{Type: typ}}
}

func mustRehypeLegacyInitDataArgs() abi.Arguments {
	typ, err := abi.NewType("tuple", "InitData", []abi.ArgumentMarshaling{
		{Name: "numeraire", Type: "address"}, {Name: "buybackDst", Type: "address"},
		{Name: "startFee", Type: "uint24"}, {Name: "endFee", Type: "uint24"},
		{Name: "durationSeconds", Type: "uint32"}, {Name: "startingTime", Type: "uint32"},
		{Name: "feeRoutingMode", Type: "uint8"},
		{Name: "feeDistributionInfo", Type: "tuple", Components: []abi.ArgumentMarshaling{
			{Name: "assetFeesToAssetBuybackWad", Type: "uint256"}, {Name: "assetFeesToNumeraireBuybackWad", Type: "uint256"},
			{Name: "assetFeesToBeneficiaryWad", Type: "uint256"}, {Name: "assetFeesToLpWad", Type: "uint256"},
			{Name: "numeraireFeesToAssetBuybackWad", Type: "uint256"}, {Name: "numeraireFeesToNumeraireBuybackWad", Type: "uint256"},
			{Name: "numeraireFeesToBeneficiaryWad", Type: "uint256"}, {Name: "numeraireFeesToLpWad", Type: "uint256"},
		}},
	})
	if err != nil {
		panic(err)
	}
	return abi.Arguments{{Type: typ}}
}

// DecodeDopplerInitData decodes abi.encode(InitData) emitted in Long create
// calldata. It also rejects values that the canonical initializer cannot use.
func DecodeDopplerInitData(data []byte) (DopplerInitData, error) {
	values, err := dopplerInitDataArgs.Unpack(data)
	if err != nil {
		return DopplerInitData{}, fmt.Errorf("decode Doppler InitData: %w", err)
	}
	if len(values) != 1 {
		return DopplerInitData{}, errors.New("decode Doppler InitData: unexpected result count")
	}
	decoded, ok := abi.ConvertType(values[0], new(dopplerInitDataABI)).(*dopplerInitDataABI)
	if !ok || decoded == nil {
		return DopplerInitData{}, errors.New("decode Doppler InitData: unexpected result")
	}
	fee, err := uint24Value(decoded.Fee, true)
	if err != nil || fee > maxDopplerLPFee {
		return DopplerInitData{}, errors.New("decode Doppler InitData: invalid fee")
	}
	tickSpacing, err := int24Value(decoded.TickSpacing)
	if err != nil || tickSpacing <= 0 {
		return DopplerInitData{}, errors.New("decode Doppler InitData: invalid tick spacing")
	}
	farTick, err := int24Value(decoded.FarTick)
	if err != nil {
		return DopplerInitData{}, errors.New("decode Doppler InitData: invalid far tick")
	}
	result := DopplerInitData{
		Fee: fee, TickSpacing: tickSpacing, FarTick: farTick, DopplerHook: decoded.DopplerHook,
		OnInitializationDopplerHookData: append([]byte(nil), decoded.OnInitializationDopplerHookData...),
		GraduationDopplerHookData:       append([]byte(nil), decoded.GraduationDopplerHookData...),
		Curves:                          make([]DopplerCurve, len(decoded.Curves)),
		Beneficiaries:                   make([]DopplerBeneficiary, len(decoded.Beneficiaries)),
	}
	for index, curve := range decoded.Curves {
		lower, lowerErr := int24Value(curve.TickLower)
		upper, upperErr := int24Value(curve.TickUpper)
		if lowerErr != nil || upperErr != nil || lower >= upper || curve.NumPositions == 0 || curve.Shares == nil || curve.Shares.Sign() <= 0 || curve.Shares.BitLen() > 256 {
			return DopplerInitData{}, fmt.Errorf("decode Doppler InitData: invalid curve %d", index)
		}
		result.Curves[index] = DopplerCurve{TickLower: lower, TickUpper: upper, NumPositions: curve.NumPositions, Shares: new(big.Int).Set(curve.Shares)}
	}
	for index, beneficiary := range decoded.Beneficiaries {
		if beneficiary.Beneficiary == (common.Address{}) || beneficiary.Shares == nil || beneficiary.Shares.Sign() <= 0 || beneficiary.Shares.BitLen() > 96 {
			return DopplerInitData{}, fmt.Errorf("decode Doppler InitData: invalid beneficiary %d", index)
		}
		result.Beneficiaries[index] = DopplerBeneficiary{Beneficiary: beneficiary.Beneficiary, Shares: new(big.Int).Set(beneficiary.Shares)}
	}
	return result, nil
}

func DecodeRehypeInitData(data []byte) (RehypeInitData, error) {
	values, err := rehypeInitDataArgs.Unpack(data)
	if err != nil {
		return decodeLegacyRehypeInitData(data, err)
	}
	if len(values) != 1 {
		return RehypeInitData{}, errors.New("decode Rehype InitData: unexpected result count")
	}
	decoded, ok := abi.ConvertType(values[0], new(rehypeInitDataABI)).(*rehypeInitDataABI)
	if !ok || decoded == nil {
		return RehypeInitData{}, errors.New("decode Rehype InitData: unexpected result")
	}
	startFee, err := uint24Value(decoded.StartFee, true)
	if err != nil || startFee > maxRehypeSwapFee {
		return RehypeInitData{}, errors.New("decode Rehype InitData: invalid start fee")
	}
	endFee, err := uint24Value(decoded.EndFee, true)
	if err != nil || endFee > startFee || endFee > maxRehypeSwapFee || startFee > endFee && decoded.DurationSeconds == 0 {
		return RehypeInitData{}, errors.New("decode Rehype InitData: invalid fee schedule")
	}
	feeShare, err := uint24Value(decoded.Integrator.FeeShare, true)
	if err != nil || feeShare > 750_000 || decoded.FeeRoutingMode > 1 {
		return RehypeInitData{}, errors.New("decode Rehype InitData: invalid routing configuration")
	}
	result := RehypeInitData{
		FormatVersion: 2, FeeDenominator: rehypeFeeDenominator,
		Numeraire: decoded.Numeraire, BuybackDst: decoded.BuybackDst,
		StartFeePips: startFee, EndFeePips: endFee, DurationSeconds: decoded.DurationSeconds,
		StartingTime: decoded.StartingTime, FeeRoutingMode: decoded.FeeRoutingMode,
		Distribution: RehypeFeeDistribution{
			AssetToAssetBuyback: decoded.Distribution.AssetToAssetBuyback, AssetToNumeraireBuyback: decoded.Distribution.AssetToNumeraireBuyback,
			AssetToBeneficiary: decoded.Distribution.AssetToBeneficiary, AssetToLP: decoded.Distribution.AssetToLP,
			NumeraireToAssetBuyback: decoded.Distribution.NumeraireToAssetBuyback, NumeraireToNumeraireBuyback: decoded.Distribution.NumeraireToNumeraireBuyback,
			NumeraireToBeneficiary: decoded.Distribution.NumeraireToBeneficiary, NumeraireToLP: decoded.Distribution.NumeraireToLP,
		},
		FeeBeneficiaries: make([]DopplerBeneficiary, len(decoded.FeeBeneficiaries)),
		Integrator:       RehypeIntegratorConfig{Integrator: decoded.Integrator.Integrator, FeeSharePips: feeShare, AssetToNumeraireRatio: decoded.Integrator.AssetToNumeraireRatio, NumeraireToAssetRatio: decoded.Integrator.NumeraireToAssetRatio, AutomaticPayout: decoded.Integrator.AutomaticPayout},
	}
	for index, beneficiary := range decoded.FeeBeneficiaries {
		if beneficiary.Beneficiary == (common.Address{}) || beneficiary.Shares == nil || beneficiary.Shares.Sign() <= 0 || beneficiary.Shares.BitLen() > 96 {
			return RehypeInitData{}, fmt.Errorf("decode Rehype InitData: invalid beneficiary %d", index)
		}
		result.FeeBeneficiaries[index] = DopplerBeneficiary{Beneficiary: beneficiary.Beneficiary, Shares: new(big.Int).Set(beneficiary.Shares)}
	}
	return result, nil
}

func decodeLegacyRehypeInitData(data []byte, currentErr error) (RehypeInitData, error) {
	values, err := rehypeLegacyInitDataArgs.Unpack(data)
	if err != nil {
		return RehypeInitData{}, fmt.Errorf("decode Rehype InitData: current=%v; legacy=%w", currentErr, err)
	}
	if len(values) != 1 {
		return RehypeInitData{}, errors.New("decode legacy Rehype InitData: unexpected result count")
	}
	decoded, ok := abi.ConvertType(values[0], new(rehypeLegacyInitDataABI)).(*rehypeLegacyInitDataABI)
	if !ok || decoded == nil {
		return RehypeInitData{}, errors.New("decode legacy Rehype InitData: unexpected result")
	}
	startFee, err := uint24Value(decoded.StartFee, true)
	if err != nil || startFee > maxRehypeSwapFee {
		return RehypeInitData{}, errors.New("decode legacy Rehype InitData: invalid start fee")
	}
	endFee, err := uint24Value(decoded.EndFee, true)
	if err != nil || endFee > startFee || startFee > endFee && decoded.DurationSeconds == 0 || decoded.FeeRoutingMode > 1 {
		return RehypeInitData{}, errors.New("decode legacy Rehype InitData: invalid fee schedule")
	}
	distribution, err := legacyRehypeDistribution(decoded.Distribution)
	if err != nil {
		return RehypeInitData{}, err
	}
	return RehypeInitData{
		FormatVersion: 1, FeeDenominator: legacyRehypeFeeDenominator,
		Numeraire: decoded.Numeraire, BuybackDst: decoded.BuybackDst,
		StartFeePips: startFee, EndFeePips: endFee, DurationSeconds: decoded.DurationSeconds,
		StartingTime: decoded.StartingTime, FeeRoutingMode: decoded.FeeRoutingMode, Distribution: distribution,
	}, nil
}

func legacyRehypeDistribution(value rehypeLegacyFeeDistributionABI) (RehypeFeeDistribution, error) {
	values := []*big.Int{
		value.AssetToAssetBuyback, value.AssetToNumeraireBuyback, value.AssetToBeneficiary, value.AssetToLP,
		value.NumeraireToAssetBuyback, value.NumeraireToNumeraireBuyback, value.NumeraireToBeneficiary, value.NumeraireToLP,
	}
	converted := make([]uint64, len(values))
	for index, item := range values {
		if item == nil || !item.IsUint64() {
			return RehypeFeeDistribution{}, fmt.Errorf("decode legacy Rehype InitData: invalid distribution value %d", index)
		}
		converted[index] = item.Uint64()
	}
	return RehypeFeeDistribution{
		AssetToAssetBuyback: converted[0], AssetToNumeraireBuyback: converted[1], AssetToBeneficiary: converted[2], AssetToLP: converted[3],
		NumeraireToAssetBuyback: converted[4], NumeraireToNumeraireBuyback: converted[5], NumeraireToBeneficiary: converted[6], NumeraireToLP: converted[7],
	}, nil
}

func RehypeHookFeePips(config RehypeInitData, launchTime, atTime uint64) (uint32, error) {
	if config.FeeDenominator == 0 || config.StartFeePips > config.FeeDenominator || config.EndFeePips > config.StartFeePips || config.StartFeePips > config.EndFeePips && config.DurationSeconds == 0 {
		return 0, errors.New("invalid Rehype fee schedule")
	}
	startingTime := uint64(config.StartingTime)
	if startingTime == 0 || startingTime <= launchTime {
		startingTime = launchTime
	}
	if config.StartFeePips == config.EndFeePips || atTime <= startingTime {
		return config.StartFeePips, nil
	}
	elapsed := atTime - startingTime
	if elapsed >= uint64(config.DurationSeconds) {
		return config.EndFeePips, nil
	}
	delta := uint64(config.StartFeePips-config.EndFeePips) * elapsed / uint64(config.DurationSeconds)
	return config.StartFeePips - uint32(delta), nil
}

func uint24Value(value *big.Int, allowZero bool) (uint32, error) {
	if value == nil || value.Sign() < 0 || value.BitLen() > 24 || !allowZero && value.Sign() == 0 {
		return 0, ErrInvalidAmount
	}
	return uint32(value.Uint64()), nil
}

func int24Value(value *big.Int) (int32, error) {
	if value == nil || !value.IsInt64() || value.Int64() < -8_388_608 || value.Int64() > 8_388_607 {
		return 0, ErrInvalidAmount
	}
	return int32(value.Int64()), nil // #nosec G115 -- range checked above.
}
