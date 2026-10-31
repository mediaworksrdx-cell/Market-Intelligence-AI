package models

type Candle struct {
	Symbol    string  `json:"symbol"`
	Timeframe string  `json:"timeframe"`
	OpenTime  int64   `json:"openTime"`
	Open      float64 `json:"open"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Close     float64 `json:"close"`
	Volume    float64 `json:"volume"`
	CloseTime int64   `json:"closeTime"`
	IsClosed  bool    `json:"isClosed"`
}

type LivePrice struct {
	InstrumentToken int64   `json:"instrumentToken"`
	Symbol          string  `json:"symbol"`
	LTP             float64 `json:"ltp"`
	Change          float64 `json:"change"`
	ChangePercent   float64 `json:"changePercent"`
	Timestamp       int64   `json:"timestamp"`
}

type Tick struct {
	Symbol    string  `json:"symbol"`
	Price     float64 `json:"price"`
	Volume    float64 `json:"volume"`
	Timestamp int64   `json:"timestamp"`
}

type MacroData struct {
	Symbol        string  `json:"symbol"`
	Value         string  `json:"value"`
	Change        float64 `json:"change"`
	ChangePercent float64 `json:"changePercent"`
}

type CryptoPrice struct {
	ID                       string  `json:"id"`
	Symbol                   string  `json:"symbol"`
	Name                     string  `json:"name"`
	CurrentPrice             float64 `json:"current_price"`
	PriceChangePercentage24h float64 `json:"price_change_percentage_24h"`
	MarketCap                float64 `json:"market_cap"`
}

// F&O Models
type FnoQuoteDto struct {
	Symbol        string   `json:"symbol"`
	Price         float64  `json:"price"`
	Change        float64  `json:"change"`
	ChangePercent float64  `json:"changePercent"`
	High          *float64 `json:"high,omitempty"`
	Low           *float64 `json:"low,omitempty"`
	Volume        *int64   `json:"volume,omitempty"`
	Timestamp     int64    `json:"timestamp"`
	Source        string   `json:"source"`
}

type FnoContractDto struct {
	Strike            float64 `json:"strike"`
	Type              string  `json:"type"` // "CE" or "PE"
	LTP               float64 `json:"ltp"`
	Change            float64 `json:"change"`
	ChangePct         float64 `json:"changePct"`
	Bid               float64 `json:"bid"`
	Ask               float64 `json:"ask"`
	Volume            int64   `json:"volume"`
	OpenInterest      int64   `json:"openInterest"`
	ImpliedVolatility float64 `json:"impliedVolatility"`
	Delta             float64 `json:"delta"`
	Gamma             float64 `json:"gamma"`
	Theta             float64 `json:"theta"`
	Vega              float64 `json:"vega"`
	IsITM             bool    `json:"isITM"`
	IsATM             bool    `json:"isATM"`
	IsOTM             bool    `json:"isOTM"`
}

type FnoStrikeDto struct {
	Strike float64        `json:"strike"`
	Call   FnoContractDto `json:"call"`
	Put    FnoContractDto `json:"put"`
	IsATM  bool           `json:"isATM"`
}

type FnoChainDto struct {
	UnderlyingSymbol string         `json:"underlyingSymbol"`
	SpotPrice        float64        `json:"spotPrice"`
	Expiry           string         `json:"expiry"`
	LotSize          int            `json:"lotSize"`
	Strikes          []FnoStrikeDto `json:"strikes"`
	TotalCallOI      int64          `json:"totalCallOI"`
	TotalPutOI       int64          `json:"totalPutOI"`
	TotalCallVolume  int64          `json:"totalCallVolume"`
	TotalPutVolume   int64          `json:"totalPutVolume"`
	PCR              float64        `json:"pcr"`
	MaxPain          float64        `json:"maxPain"`
	Timestamp        string         `json:"timestamp"`
	Source           string         `json:"source"`
}

type FnoStatusDto struct {
	Engine              string `json:"engine"`
	IsIsolated          bool   `json:"isIsolated"`
	Plan                string `json:"plan"`
	IsVentureReady      bool   `json:"isVentureReady"`
	HasDedicatedKey     bool   `json:"hasDedicatedKey"`
	ActiveKeyPreview    string `json:"activeKeyPreview"`
	CallsPerMinuteLimit int    `json:"callsPerMinuteLimit"`
	Status              string `json:"status"`
}

// SMC Models
type SwingType string

const (
	SwingHigh SwingType = "HIGH"
	SwingLow  SwingType = "LOW"
)

type SwingPoint struct {
	Type      SwingType `json:"type"`
	Price     float64   `json:"price"`
	Timestamp int64     `json:"timestamp"`
}

type EventType string

const (
	EventBOS   EventType = "BOS"
	EventCHoCH EventType = "CHoCH"
)

type MarketStructureEvent struct {
	Type                       EventType `json:"type"`
	Timestamp                  int64     `json:"timestamp"`
	Price                      float64   `json:"price"`
	BrokenSwingPointTimestamp int64     `json:"brokenSwingPointTimestamp"`
}

type FVGDirection string

const (
	DirectionBullish FVGDirection = "BULLISH"
	DirectionBearish FVGDirection = "BEARISH"
)

type OrderBlock struct {
	Direction   FVGDirection `json:"direction"`
	Top         float64      `json:"top"`
	Bottom      float64      `json:"bottom"`
	Timestamp   int64        `json:"timestamp"`
	IsMitigated bool         `json:"isMitigated"`
}

type FairValueGap struct {
	ID          string       `json:"id"`
	Direction   FVGDirection `json:"direction"`
	Top         float64      `json:"top"`
	Bottom      float64      `json:"bottom"`
	CEPrice     float64      `json:"cePrice"`
	CandleIndex int          `json:"candleIndex"`
	Timestamp   int64        `json:"timestamp"`
	IsMitigated bool         `json:"isMitigated"`
	IsInverse   bool         `json:"isInverse"`
}

type BreakerBlock struct {
	ID              string       `json:"id"`
	Direction       FVGDirection `json:"direction"`
	Top             float64      `json:"top"`
	Bottom          float64      `json:"bottom"`
	OriginTimestamp int64        `json:"originTimestamp"`
	BrokenTimestamp int64        `json:"brokenTimestamp"`
	IsMitigated     bool         `json:"isMitigated"`
}

type LiquiditySweep struct {
	Type        string  `json:"type"` // "BSL" or "SSL"
	SweepPrice  float64 `json:"sweepPrice"`
	LevelPrice  float64 `json:"levelPrice"`
	CandleIndex int     `json:"candleIndex"`
	Timestamp   int64   `json:"timestamp"`
}

type SmcSetup struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	StrategyType     string  `json:"strategyType"`
	Direction        string  `json:"direction"`
	EntryPrice       float64 `json:"entryPrice"`
	StopLoss         float64 `json:"stopLoss"`
	Target1          float64 `json:"target1"`
	Target2          float64 `json:"target2"`
	RiskReward       float64 `json:"riskReward"`
	Conviction       int     `json:"conviction"`
	CandleIndex      int     `json:"candleIndex"`
	FormationTime    int64   `json:"formationTime"`
	ConfirmationTime int64   `json:"confirmationTime"`
	IsMitigated      bool    `json:"isMitigated"`
	Explanation      string  `json:"explanation"`
}

type PremiumDiscountZone struct {
	LegHigh     float64 `json:"legHigh"`
	LegLow      float64 `json:"legLow"`
	Equilibrium float64 `json:"equilibrium"`
}

type LiquidityZone struct {
	Type           string  `json:"type"`
	PriceLevel     float64 `json:"priceLevel"`
	StartTimestamp int64   `json:"startTimestamp"`
	EndTimestamp   int64   `json:"endTimestamp"`
}

type ExplanationComponent struct {
	ComponentName string            `json:"componentName"`
	Reasoning     string            `json:"reasoning"`
	Details       map[string]string `json:"details"`
}

type MarketBias string

const (
	BiasBullish MarketBias = "BULLISH"
	BiasBearish MarketBias = "BEARISH"
	BiasRanging MarketBias = "RANGING"
)

type SMCAnalysisResult struct {
	Bias                 MarketBias             `json:"bias"`
	SwingPoints          []SwingPoint           `json:"swingPoints"`
	StructureEvents      []MarketStructureEvent `json:"structureEvents"`
	OrderBlocks          []OrderBlock           `json:"orderBlocks"`
	FairValueGaps        []FairValueGap         `json:"fairValueGaps"`
	BreakerBlocks        []BreakerBlock         `json:"breakerBlocks"`
	LiquiditySweeps      []LiquiditySweep       `json:"liquiditySweeps"`
	LiquidityZones       []LiquidityZone        `json:"liquidityZones"`
	PremiumDiscountZone  *PremiumDiscountZone   `json:"premiumDiscountZone"`
	Setups               []SmcSetup             `json:"setups"`
	Explanation          ExplanationComponent   `json:"explanation"`
}
