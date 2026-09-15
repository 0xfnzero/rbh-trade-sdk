package rbhtrade

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

type Call struct {
	To    common.Address
	Data  []byte
	Value *big.Int
}

type PoolKey struct {
	Currency0   common.Address `abi:"currency0"`
	Currency1   common.Address `abi:"currency1"`
	Fee         uint32         `abi:"fee"`
	TickSpacing int32          `abi:"tickSpacing"`
	Hooks       common.Address `abi:"hooks"`
}

type poolKeyABI struct {
	Currency0   common.Address `abi:"currency0"`
	Currency1   common.Address `abi:"currency1"`
	Fee         *big.Int       `abi:"fee"`
	TickSpacing *big.Int       `abi:"tickSpacing"`
	Hooks       common.Address `abi:"hooks"`
}

type exactInputSingleABI struct {
	PoolKey          poolKeyABI `abi:"poolKey"`
	ZeroForOne       bool       `abi:"zeroForOne"`
	AmountIn         *big.Int   `abi:"amountIn"`
	AmountOutMinimum *big.Int   `abi:"amountOutMinimum"`
	MinHopPriceX36   *big.Int   `abi:"minHopPriceX36"`
	HookData         []byte     `abi:"hookData"`
}

type ExactInputRequest struct {
	PoolKey          PoolKey
	CurrencyIn       common.Address
	CurrencyOut      common.Address
	AmountIn         *big.Int
	AmountOutMinimum *big.Int
	MinHopPriceX36   *big.Int
	HookData         []byte
	Deadline         uint64
}

// V3Hop describes one fee-qualified Uniswap V3 pool in forward swap order.
type V3Hop struct {
	TokenIn  common.Address
	TokenOut common.Address
	Fee      uint32
}

// V3ToV4ExactInputRequest atomically converts an ERC-20 funding asset through
// V3, then spends all of the intermediate currency in one V4 pool.
type V3ToV4ExactInputRequest struct {
	V3Path             []V3Hop
	V4PoolKey          PoolKey
	CurrencyOut        common.Address
	AmountIn           *big.Int
	V3AmountOutMinimum *big.Int
	AmountOutMinimum   *big.Int
	V3MinHopPricesX36  []*big.Int
	V4MinHopPriceX36   *big.Int
	HookData           []byte
	Deadline           uint64
}

// WETHToNativeV4ExactInputRequest atomically pulls WETH through Permit2,
// unwraps it in Universal Router, and spends the resulting native currency in
// one V4 pool.
type WETHToNativeV4ExactInputRequest struct {
	V4PoolKey        PoolKey
	CurrencyOut      common.Address
	AmountIn         *big.Int
	AmountOutMinimum *big.Int
	V4MinHopPriceX36 *big.Int
	HookData         []byte
	Deadline         uint64
}

// V4ToV3ExactInputRequest spends a fixed ERC-20 amount in V4, then routes the
// complete intermediate output through one or more V3 pools.
type V4ToV3ExactInputRequest struct {
	V4PoolKey          PoolKey
	CurrencyIn         common.Address
	AmountIn           *big.Int
	V4AmountOutMinimum *big.Int
	V3Path             []V3Hop
	V3AmountOutMinimum *big.Int
	V4MinHopPriceX36   *big.Int
	V3MinHopPricesX36  []*big.Int
	HookData           []byte
	Deadline           uint64
}

type QuoteExactInputRequest struct {
	PoolKey    PoolKey
	CurrencyIn common.Address
	AmountIn   *big.Int
	HookData   []byte
}

type QuoteResult struct {
	AmountOut   *big.Int
	GasEstimate *big.Int
}

type V3QuoteExactInputSingleRequest struct {
	TokenIn  common.Address
	TokenOut common.Address
	Fee      uint32
	AmountIn *big.Int
}

type V3QuoteResult struct {
	AmountOut               *big.Int
	SqrtPriceX96After       *big.Int
	InitializedTicksCrossed uint32
	GasEstimate             *big.Int
}

type Slot0 struct {
	SqrtPriceX96 *big.Int
	Tick         int32
	ProtocolFee  uint32
	LPFee        uint32
}

type LongCreateParams struct {
	InitialSupply         *big.Int       `abi:"initialSupply"`
	NumTokensToSell       *big.Int       `abi:"numTokensToSell"`
	Numeraire             common.Address `abi:"numeraire"`
	TokenFactory          common.Address `abi:"tokenFactory"`
	TokenFactoryData      []byte         `abi:"tokenFactoryData"`
	GovernanceFactory     common.Address `abi:"governanceFactory"`
	GovernanceFactoryData []byte         `abi:"governanceFactoryData"`
	PoolInitializer       common.Address `abi:"poolInitializer"`
	PoolInitializerData   []byte         `abi:"poolInitializerData"`
	LiquidityMigrator     common.Address `abi:"liquidityMigrator"`
	LiquidityMigratorData []byte         `abi:"liquidityMigratorData"`
	Integrator            common.Address `abi:"integrator"`
	Salt                  [32]byte       `abi:"salt"`
}

type DopplerCurve struct {
	TickLower    int32
	TickUpper    int32
	NumPositions uint16
	Shares       *big.Int
}

type DopplerBeneficiary struct {
	Beneficiary common.Address
	Shares      *big.Int
}

// DopplerInitData is the decoded poolInitializerData used by Long's
// DopplerHookInitializer. Decoding is local and requires no chain reads.
type DopplerInitData struct {
	Fee                             uint32
	TickSpacing                     int32
	FarTick                         int32
	Curves                          []DopplerCurve
	Beneficiaries                   []DopplerBeneficiary
	DopplerHook                     common.Address
	OnInitializationDopplerHookData []byte
	GraduationDopplerHookData       []byte
}

type RehypeFeeDistribution struct {
	AssetToAssetBuyback         uint64
	AssetToNumeraireBuyback     uint64
	AssetToBeneficiary          uint64
	AssetToLP                   uint64
	NumeraireToAssetBuyback     uint64
	NumeraireToNumeraireBuyback uint64
	NumeraireToBeneficiary      uint64
	NumeraireToLP               uint64
}

type RehypeIntegratorConfig struct {
	Integrator            common.Address
	FeeSharePips          uint32
	AssetToNumeraireRatio uint32
	NumeraireToAssetRatio uint32
	AutomaticPayout       bool
}

type RehypeInitData struct {
	FormatVersion    uint8
	FeeDenominator   uint32
	Numeraire        common.Address
	BuybackDst       common.Address
	StartFeePips     uint32
	EndFeePips       uint32
	DurationSeconds  uint32
	StartingTime     uint32
	FeeRoutingMode   uint8
	Distribution     RehypeFeeDistribution
	FeeBeneficiaries []DopplerBeneficiary
	Integrator       RehypeIntegratorConfig
}

type O1LaunchParams struct {
	TokenName             string         `abi:"tokenName"`
	TokenSymbol           string         `abi:"tokenSymbol"`
	TokenContractURI      string         `abi:"tokenContractURI"`
	CreatorSalt           [32]byte       `abi:"creatorSalt"`
	QuoteToken            common.Address `abi:"quoteToken"`
	ExpectedConfigVersion uint64         `abi:"expectedConfigVersion"`
	Deadline              uint64         `abi:"deadline"`
	MetadataEditable      bool           `abi:"metadataEditable"`
	MetadataKeys          []string       `abi:"metadataKeys"`
	MetadataValues        []string       `abi:"metadataValues"`
}

type O1LaunchBuyParams struct {
	FundingToken common.Address `abi:"fundingToken"`
	AmountIn     *big.Int       `abi:"amountIn"`
	MinAmountOut *big.Int       `abi:"minAmountOut"`
	RouteData    []byte         `abi:"routeData"`
}

type BagsLaunchParams struct {
	Name        string
	Symbol      string
	MetadataURI string
	Partner     common.Address
	Claimers    []common.Address
	BPS         []uint16
}

type PAIRAllocation struct {
	QuoteToken common.Address `abi:"quoteToken"`
	WeightBPS  uint16         `abi:"weightBps"`
}

type PAIRLaunchParams struct {
	Name                    string           `abi:"name"`
	Symbol                  string           `abi:"symbol"`
	MetadataURI             string           `abi:"metadataURI"`
	MetadataHash            [32]byte         `abi:"metadataHash"`
	Allocations             []PAIRAllocation `abi:"allocations"`
	CreatorFeeRecipient     common.Address   `abi:"creatorFeeRecipient"`
	DeveloperBuyRecipient   common.Address   `abi:"developerBuyRecipient"`
	DeveloperBuyPairIndex   uint8            `abi:"developerBuyPairIndex"`
	DeveloperTokenAmountOut *big.Int         `abi:"developerTokenAmountOut"`
	MaxQuoteAmountIn        *big.Int         `abi:"maxQuoteAmountIn"`
	Deadline                *big.Int         `abi:"deadline"`
}

type PoolsDistribution struct {
	Strategy   common.Address `abi:"strategy"`
	Amount     *big.Int       `abi:"amount"`
	ConfigData []byte         `abi:"configData"`
}
