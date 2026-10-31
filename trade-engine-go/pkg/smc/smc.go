package smc

import (
	"fmt"
	"math"

	"github.com/marketintelligence/tradeengine/pkg/models"
)

type Engine struct {
	SwingPointLookback int
}

func NewEngine() *Engine {
	return &Engine{
		SwingPointLookback: 3,
	}
}

func (e *Engine) Analyze(candles []models.Candle) models.SMCAnalysisResult {
	emptyExplanation := models.ExplanationComponent{
		ComponentName: "Market Structure (SMC)",
		Reasoning:     "Insufficient data",
		Details:       map[string]string{},
	}

	fvgs := e.findFairValueGaps(candles)

	if len(candles) < e.SwingPointLookback*2+1 {
		return models.SMCAnalysisResult{
			Bias:            models.BiasRanging,
			SwingPoints:     []models.SwingPoint{},
			StructureEvents: []models.MarketStructureEvent{},
			OrderBlocks:     []models.OrderBlock{},
			FairValueGaps:   fvgs,
			BreakerBlocks:   []models.BreakerBlock{},
			LiquiditySweeps: []models.LiquiditySweep{},
			LiquidityZones:  []models.LiquidityZone{},
			Setups:          []models.SmcSetup{},
			Explanation:     emptyExplanation,
		}
	}

	swingPoints := e.findSwingPoints(candles)
	if len(swingPoints) < 2 {
		return models.SMCAnalysisResult{
			Bias:            models.BiasRanging,
			SwingPoints:     swingPoints,
			StructureEvents: []models.MarketStructureEvent{},
			OrderBlocks:     []models.OrderBlock{},
			FairValueGaps:   fvgs,
			BreakerBlocks:   []models.BreakerBlock{},
			LiquiditySweeps: []models.LiquiditySweep{},
			LiquidityZones:  []models.LiquidityZone{},
			Setups:          []models.SmcSetup{},
			Explanation:     emptyExplanation,
		}
	}

	bias, structureEvents := e.determineStructureAndBias(swingPoints)
	orderBlocks := e.findOrderBlocks(candles, structureEvents)
	breakers := e.findBreakerBlocks(candles, orderBlocks)
	sweeps := e.findLiquiditySweeps(candles, swingPoints)
	liquidityZones := e.findLiquidityZones(swingPoints)
	pdZone := e.calculatePDZone(swingPoints)

	setups := e.generateSetups(candles, swingPoints, orderBlocks, fvgs, breakers, sweeps, pdZone)

	lastEventStr := "None"
	if len(structureEvents) > 0 {
		last := structureEvents[len(structureEvents)-1]
		lastEventStr = fmt.Sprintf("%s @ %.2f", last.Type, last.Price)
	}

	rangePosition := "EQUILIBRIUM"
	if pdZone != nil && len(candles) > 0 {
		if candles[len(candles)-1].Close > pdZone.Equilibrium {
			rangePosition = "PREMIUM"
		} else {
			rangePosition = "DISCOUNT"
		}
	}

	explanation := models.ExplanationComponent{
		ComponentName: "Market Structure (SMC)",
		Reasoning:     fmt.Sprintf("Institutional bias identified as %s following %s.", bias, lastEventStr),
		Details: map[string]string{
			"Bias":            string(bias),
			"Last Event":      lastEventStr,
			"Liquidity Pools": fmt.Sprintf("%d Zones", len(liquidityZones)),
			"Range Position":  rangePosition,
			"Active Setups":   fmt.Sprintf("%d Institutional Setups", len(setups)),
		},
	}

	return models.SMCAnalysisResult{
		Bias:                bias,
		SwingPoints:         swingPoints,
		StructureEvents:     structureEvents,
		OrderBlocks:         orderBlocks,
		FairValueGaps:       fvgs,
		BreakerBlocks:       breakers,
		LiquiditySweeps:     sweeps,
		LiquidityZones:      liquidityZones,
		PremiumDiscountZone: pdZone,
		Setups:              setups,
		Explanation:         explanation,
	}
}

func (e *Engine) findSwingPoints(candles []models.Candle) []models.SwingPoint {
	var points []models.SwingPoint
	n := len(candles)
	for i := e.SwingPointLookback; i < n-e.SwingPointLookback; i++ {
		center := candles[i]
		isHigh := true
		isLow := true

		for j := i - e.SwingPointLookback; j < i; j++ {
			if candles[j].High > center.High {
				isHigh = false
			}
			if candles[j].Low < center.Low {
				isLow = false
			}
		}

		for j := i + 1; j <= i+e.SwingPointLookback; j++ {
			if candles[j].High >= center.High {
				isHigh = false
			}
			if candles[j].Low <= center.Low {
				isLow = false
			}
		}

		if isHigh {
			points = append(points, models.SwingPoint{
				Type:      models.SwingHigh,
				Price:     center.High,
				Timestamp: center.OpenTime,
			})
		} else if isLow {
			points = append(points, models.SwingPoint{
				Type:      models.SwingLow,
				Price:     center.Low,
				Timestamp: center.OpenTime,
			})
		}
	}
	return points
}

func (e *Engine) determineStructureAndBias(swings []models.SwingPoint) (models.MarketBias, []models.MarketStructureEvent) {
	var events []models.MarketStructureEvent
	if len(swings) < 3 {
		return models.BiasRanging, events
	}

	var lastHigh, lastLow *models.SwingPoint
	for i := range swings {
		if swings[i].Type == models.SwingHigh && lastHigh == nil {
			lastHigh = &swings[i]
		}
		if swings[i].Type == models.SwingLow && lastLow == nil {
			lastLow = &swings[i]
		}
	}

	if lastHigh == nil || lastLow == nil {
		return models.BiasRanging, events
	}

	var isUptrend *bool

	for _, pt := range swings {
		if pt.Type == models.SwingHigh {
			if pt.Price > lastHigh.Price {
				if isUptrend != nil && *isUptrend {
					events = append(events, models.MarketStructureEvent{
						Type:                       models.EventBOS,
						Timestamp:                  pt.Timestamp,
						Price:                      pt.Price,
						BrokenSwingPointTimestamp: lastHigh.Timestamp,
					})
				} else {
					events = append(events, models.MarketStructureEvent{
						Type:                       models.EventCHoCH,
						Timestamp:                  pt.Timestamp,
						Price:                      pt.Price,
						BrokenSwingPointTimestamp: lastHigh.Timestamp,
					})
					t := true
					isUptrend = &t
				}
			}
			lastHigh = &pt
		} else {
			if pt.Price < lastLow.Price {
				if isUptrend != nil && !*isUptrend {
					events = append(events, models.MarketStructureEvent{
						Type:                       models.EventBOS,
						Timestamp:                  pt.Timestamp,
						Price:                      pt.Price,
						BrokenSwingPointTimestamp: lastLow.Timestamp,
					})
				} else {
					events = append(events, models.MarketStructureEvent{
						Type:                       models.EventCHoCH,
						Timestamp:                  pt.Timestamp,
						Price:                      pt.Price,
						BrokenSwingPointTimestamp: lastLow.Timestamp,
					})
					f := false
					isUptrend = &f
				}
			}
			lastLow = &pt
		}
	}

	bias := models.BiasRanging
	if isUptrend != nil {
		if *isUptrend {
			bias = models.BiasBullish
		} else {
			bias = models.BiasBearish
		}
	}
	return bias, events
}

func (e *Engine) findOrderBlocks(candles []models.Candle, events []models.MarketStructureEvent) []models.OrderBlock {
	var obs []models.OrderBlock
	candleMap := make(map[int64]int, len(candles))
	for idx, c := range candles {
		candleMap[c.OpenTime] = idx
	}

	for _, ev := range events {
		idx, ok := candleMap[ev.Timestamp]
		if !ok || idx < 2 {
			continue
		}
		c := candles[idx]

		if c.Close > c.Open {
			// Bullish expansion: find preceding bearish candle
			obCandle := findLastOpposingCandle(candles, idx, false)
			if obCandle != nil {
				obs = append(obs, models.OrderBlock{
					Direction:   models.DirectionBullish,
					Top:         obCandle.High,
					Bottom:      obCandle.Low,
					Timestamp:   obCandle.OpenTime,
					IsMitigated: false,
				})
			}
		} else {
			// Bearish expansion: find preceding bullish candle
			obCandle := findLastOpposingCandle(candles, idx, true)
			if obCandle != nil {
				obs = append(obs, models.OrderBlock{
					Direction:   models.DirectionBearish,
					Top:         obCandle.High,
					Bottom:      obCandle.Low,
					Timestamp:   obCandle.OpenTime,
					IsMitigated: false,
				})
			}
		}
	}
	return obs
}

func (e *Engine) findFairValueGaps(candles []models.Candle) []models.FairValueGap {
	var fvgs []models.FairValueGap
	if len(candles) < 3 {
		return fvgs
	}

	for i := 2; i < len(candles); i++ {
		c0 := candles[i-2]
		c2 := candles[i]

		// Bullish FVG
		if c2.Low > c0.High {
			top := c2.Low
			bottom := c0.High
			ce := (top + bottom) / 2.0
			mitigated := false
			for j := i + 1; j < len(candles); j++ {
				if candles[j].Low <= ce {
					mitigated = true
					break
				}
			}
			fvgs = append(fvgs, models.FairValueGap{
				ID:          fmt.Sprintf("FVG-BULL-%d", i),
				Direction:   models.DirectionBullish,
				Top:         top,
				Bottom:      bottom,
				CEPrice:     ce,
				CandleIndex: i,
				Timestamp:   c2.OpenTime,
				IsMitigated: mitigated,
			})
		} else if c2.High < c0.Low { // Bearish FVG
			top := c0.Low
			bottom := c2.High
			ce := (top + bottom) / 2.0
			mitigated := false
			for j := i + 1; j < len(candles); j++ {
				if candles[j].High >= ce {
					mitigated = true
					break
				}
			}
			fvgs = append(fvgs, models.FairValueGap{
				ID:          fmt.Sprintf("FVG-BEAR-%d", i),
				Direction:   models.DirectionBearish,
				Top:         top,
				Bottom:      bottom,
				CEPrice:     ce,
				CandleIndex: i,
				Timestamp:   c2.OpenTime,
				IsMitigated: mitigated,
			})
		}
	}
	return fvgs
}

func (e *Engine) findBreakerBlocks(candles []models.Candle, obs []models.OrderBlock) []models.BreakerBlock {
	var breakers []models.BreakerBlock
	for _, ob := range obs {
		if ob.Direction == models.DirectionBearish {
			// Bearish OB broken upwards -> Bullish Breaker
			for _, c := range candles {
				if c.OpenTime > ob.Timestamp && c.Close > ob.Top {
					breakers = append(breakers, models.BreakerBlock{
						ID:              fmt.Sprintf("BRK-BULL-%d", ob.Timestamp),
						Direction:       models.DirectionBullish,
						Top:             ob.Top,
						Bottom:          ob.Bottom,
						OriginTimestamp: ob.Timestamp,
						BrokenTimestamp: c.OpenTime,
						IsMitigated:     false,
					})
					break
				}
			}
		} else {
			// Bullish OB broken downwards -> Bearish Breaker
			for _, c := range candles {
				if c.OpenTime > ob.Timestamp && c.Close < ob.Bottom {
					breakers = append(breakers, models.BreakerBlock{
						ID:              fmt.Sprintf("BRK-BEAR-%d", ob.Timestamp),
						Direction:       models.DirectionBearish,
						Top:             ob.Top,
						Bottom:          ob.Bottom,
						OriginTimestamp: ob.Timestamp,
						BrokenTimestamp: c.OpenTime,
						IsMitigated:     false,
					})
					break
				}
			}
		}
	}
	return breakers
}

func (e *Engine) findLiquiditySweeps(candles []models.Candle, swings []models.SwingPoint) []models.LiquiditySweep {
	var sweeps []models.LiquiditySweep
	for i := 1; i < len(candles); i++ {
		c := candles[i]
		for _, sw := range swings {
			if sw.Timestamp < c.OpenTime {
				if sw.Type == models.SwingHigh && c.High > sw.Price && c.Close < sw.Price {
					sweeps = append(sweeps, models.LiquiditySweep{
						Type:        "BSL",
						SweepPrice:  c.High,
						LevelPrice:  sw.Price,
						CandleIndex: i,
						Timestamp:   c.OpenTime,
					})
				} else if sw.Type == models.SwingLow && c.Low < sw.Price && c.Close > sw.Price {
					sweeps = append(sweeps, models.LiquiditySweep{
						Type:        "SSL",
						SweepPrice:  c.Low,
						LevelPrice:  sw.Price,
						CandleIndex: i,
						Timestamp:   c.OpenTime,
					})
				}
			}
		}
	}
	return sweeps
}

func (e *Engine) findLiquidityZones(swings []models.SwingPoint) []models.LiquidityZone {
	var zones []models.LiquidityZone
	threshold := 0.0015

	var highs, lows []models.SwingPoint
	for _, s := range swings {
		if s.Type == models.SwingHigh {
			highs = append(highs, s)
		} else {
			lows = append(lows, s)
		}
	}

	for i := 0; i < len(highs); i++ {
		for j := i + 1; j < len(highs); j++ {
			avg := (highs[i].Price + highs[j].Price) / 2.0
			diff := math.Abs(highs[i].Price - highs[j].Price)
			if avg > 0 && (diff/avg) < threshold {
				zones = append(zones, models.LiquidityZone{
					Type:           "EQUAL_HIGHS",
					PriceLevel:     highs[i].Price,
					StartTimestamp: highs[i].Timestamp,
					EndTimestamp:   highs[j].Timestamp,
				})
			}
		}
	}

	for i := 0; i < len(lows); i++ {
		for j := i + 1; j < len(lows); j++ {
			avg := (lows[i].Price + lows[j].Price) / 2.0
			diff := math.Abs(lows[i].Price - lows[j].Price)
			if avg > 0 && (diff/avg) < threshold {
				zones = append(zones, models.LiquidityZone{
					Type:           "EQUAL_LOWS",
					PriceLevel:     lows[i].Price,
					StartTimestamp: lows[i].Timestamp,
					EndTimestamp:   lows[j].Timestamp,
				})
			}
		}
	}
	return zones
}

func (e *Engine) calculatePDZone(swings []models.SwingPoint) *models.PremiumDiscountZone {
	if len(swings) < 2 {
		return nil
	}
	var lastHigh, lastLow *models.SwingPoint
	for i := len(swings) - 1; i >= 0; i-- {
		if swings[i].Type == models.SwingHigh && lastHigh == nil {
			lastHigh = &swings[i]
		}
		if swings[i].Type == models.SwingLow && lastLow == nil {
			lastLow = &swings[i]
		}
		if lastHigh != nil && lastLow != nil {
			break
		}
	}
	if lastHigh == nil || lastLow == nil {
		return nil
	}
	eq := (lastHigh.Price + lastLow.Price) / 2.0
	return &models.PremiumDiscountZone{
		LegHigh:     lastHigh.Price,
		LegLow:      lastLow.Price,
		Equilibrium: eq,
	}
}

func (e *Engine) generateSetups(
	candles []models.Candle,
	swings []models.SwingPoint,
	obs []models.OrderBlock,
	fvgs []models.FairValueGap,
	breakers []models.BreakerBlock,
	sweeps []models.LiquiditySweep,
	pdZone *models.PremiumDiscountZone,
) []models.SmcSetup {
	var setups []models.SmcSetup
	if len(candles) == 0 {
		return setups
	}
	lastIdx := len(candles) - 1
	lastCandle := candles[lastIdx]
	currentPrice := lastCandle.Close

	// 1. Demand Order Block Retest (Bullish)
	for i := len(obs) - 1; i >= 0; i-- {
		ob := obs[i]
		if ob.Direction == models.DirectionBullish && !ob.IsMitigated {
			entry := ob.Top
			sl := ob.Bottom * 0.995
			risk := math.Max(0.01, entry-sl)
			setups = append(setups, models.SmcSetup{
				ID:               "SETUP-OB-DEMAND",
				Name:             "Demand Order Block Retest",
				StrategyType:     "ORDER_BLOCK_DEMAND_RETEST",
				Direction:        "bullish",
				EntryPrice:       round2(entry),
				StopLoss:         round2(sl),
				Target1:          round2(entry + risk*2.0),
				Target2:          round2(entry + risk*3.5),
				RiskReward:       2.5,
				Conviction:       88,
				CandleIndex:      lastIdx,
				FormationTime:    ob.Timestamp,
				ConfirmationTime: lastCandle.OpenTime,
				Explanation:      "Institutional demand mitigation retest at active order block zone.",
			})
			break
		}
	}

	// 2. Supply Order Block Retest (Bearish)
	for i := len(obs) - 1; i >= 0; i-- {
		ob := obs[i]
		if ob.Direction == models.DirectionBearish && !ob.IsMitigated {
			entry := ob.Bottom
			sl := ob.Top * 1.005
			risk := math.Max(0.01, sl-entry)
			setups = append(setups, models.SmcSetup{
				ID:               "SETUP-OB-SUPPLY",
				Name:             "Supply Order Block Retest",
				StrategyType:     "ORDER_BLOCK_SUPPLY_RETEST",
				Direction:        "bearish",
				EntryPrice:       round2(entry),
				StopLoss:         round2(sl),
				Target1:          round2(entry - risk*2.0),
				Target2:          round2(entry - risk*3.5),
				RiskReward:       2.5,
				Conviction:       88,
				CandleIndex:      lastIdx,
				FormationTime:    ob.Timestamp,
				ConfirmationTime: lastCandle.OpenTime,
				Explanation:      "Institutional supply mitigation retest at active order block zone.",
			})
			break
		}
	}

	// 3. FVG Retracement (Bullish)
	for i := len(fvgs) - 1; i >= 0; i-- {
		fvg := fvgs[i]
		if fvg.Direction == models.DirectionBullish && !fvg.IsMitigated {
			entry := fvg.CEPrice
			sl := fvg.Bottom * 0.997
			risk := math.Max(0.01, entry-sl)
			setups = append(setups, models.SmcSetup{
				ID:               "SETUP-FVG-BULL",
				Name:             "Bullish FVG Retracement",
				StrategyType:     "FVG_BULLISH_RETRACEMENT",
				Direction:        "bullish",
				EntryPrice:       round2(entry),
				StopLoss:         round2(sl),
				Target1:          round2(entry + risk*2.0),
				Target2:          round2(entry + risk*3.2),
				RiskReward:       2.4,
				Conviction:       84,
				CandleIndex:      fvg.CandleIndex,
				FormationTime:    fvg.Timestamp,
				ConfirmationTime: lastCandle.OpenTime,
				Explanation:      "Consequent encroachment fill on unmitigated bullish imbalance.",
			})
			break
		}
	}

	// 4. FVG Retracement (Bearish)
	for i := len(fvgs) - 1; i >= 0; i-- {
		fvg := fvgs[i]
		if fvg.Direction == models.DirectionBearish && !fvg.IsMitigated {
			entry := fvg.CEPrice
			sl := fvg.Top * 1.003
			risk := math.Max(0.01, sl-entry)
			setups = append(setups, models.SmcSetup{
				ID:               "SETUP-FVG-BEAR",
				Name:             "Bearish FVG Retracement",
				StrategyType:     "FVG_BEARISH_RETRACEMENT",
				Direction:        "bearish",
				EntryPrice:       round2(entry),
				StopLoss:         round2(sl),
				Target1:          round2(entry - risk*2.0),
				Target2:          round2(entry - risk*3.2),
				RiskReward:       2.4,
				Conviction:       84,
				CandleIndex:      fvg.CandleIndex,
				FormationTime:    fvg.Timestamp,
				ConfirmationTime: lastCandle.OpenTime,
				Explanation:      "Consequent encroachment fill on unmitigated bearish imbalance.",
			})
			break
		}
	}

	// 5. Breaker Blocks Retest
	if len(breakers) > 0 {
		brk := breakers[len(breakers)-1]
		if !brk.IsMitigated {
			if brk.Direction == models.DirectionBullish {
				entry := brk.Top
				sl := brk.Bottom * 0.995
				risk := math.Max(0.01, entry-sl)
				setups = append(setups, models.SmcSetup{
					ID:               "SETUP-BRK-BULL",
					Name:             "Bullish Breaker Retest",
					StrategyType:     "BREAKER_BLOCK_RETEST",
					Direction:        "bullish",
					EntryPrice:       round2(entry),
					StopLoss:         round2(sl),
					Target1:          round2(entry + risk*2.2),
					Target2:          round2(entry + risk*3.5),
					RiskReward:       2.6,
					Conviction:       82,
					CandleIndex:      lastIdx,
					FormationTime:    brk.BrokenTimestamp,
					ConfirmationTime: lastCandle.OpenTime,
					Explanation:      "Failed bearish OB flipped to institutional bullish demand support.",
				})
			} else {
				entry := brk.Bottom
				sl := brk.Top * 1.005
				risk := math.Max(0.01, sl-entry)
				setups = append(setups, models.SmcSetup{
					ID:               "SETUP-BRK-BEAR",
					Name:             "Bearish Breaker Retest",
					StrategyType:     "BREAKER_BLOCK_RETEST",
					Direction:        "bearish",
					EntryPrice:       round2(entry),
					StopLoss:         round2(sl),
					Target1:          round2(entry - risk*2.2),
					Target2:          round2(entry - risk*3.5),
					RiskReward:       2.6,
					Conviction:       82,
					CandleIndex:      lastIdx,
					FormationTime:    brk.BrokenTimestamp,
					ConfirmationTime: lastCandle.OpenTime,
					Explanation:      "Failed bullish OB flipped to institutional bearish supply resistance.",
				})
			}
		}
	}

	// 6. Liquidity Sweep Reversal
	if len(sweeps) > 0 {
		sw := sweeps[len(sweeps)-1]
		if (lastIdx - sw.CandleIndex) <= 8 {
			if sw.Type == "SSL" {
				entry := currentPrice
				sl := sw.SweepPrice * 0.996
				risk := math.Max(0.01, entry-sl)
				setups = append(setups, models.SmcSetup{
					ID:               "SETUP-SWEEP-SSL",
					Name:             "SSL Liquidity Pool Sweep (Bullish)",
					StrategyType:     "LIQUIDITY_SWEEP_REVERSAL",
					Direction:        "bullish",
					EntryPrice:       round2(entry),
					StopLoss:         round2(sl),
					Target1:          round2(entry + risk*2.0),
					Target2:          round2(entry + risk*3.4),
					RiskReward:       2.5,
					Conviction:       86,
					CandleIndex:      sw.CandleIndex,
					FormationTime:    sw.Timestamp,
					ConfirmationTime: lastCandle.OpenTime,
					Explanation:      "Sell-side liquidity purged below swing low with instant institutional reclaim.",
				})
			} else {
				entry := currentPrice
				sl := sw.SweepPrice * 1.004
				risk := math.Max(0.01, sl-entry)
				setups = append(setups, models.SmcSetup{
					ID:               "SETUP-SWEEP-BSL",
					Name:             "BSL Liquidity Pool Sweep (Bearish)",
					StrategyType:     "LIQUIDITY_SWEEP_REVERSAL",
					Direction:        "bearish",
					EntryPrice:       round2(entry),
					StopLoss:         round2(sl),
					Target1:          round2(entry - risk*2.0),
					Target2:          round2(entry - risk*3.4),
					RiskReward:       2.5,
					Conviction:       86,
					CandleIndex:      sw.CandleIndex,
					FormationTime:    sw.Timestamp,
					ConfirmationTime: lastCandle.OpenTime,
					Explanation:      "Buy-side liquidity swept above swing high with sharp rejection into range.",
				})
			}
		}
	}

	// 7. Dealing Range OTE (61.8% - 78.6% Optimal Trade Entry)
	if pdZone != nil {
		high := pdZone.LegHigh
		low := pdZone.LegLow
		rng := high - low
		if rng > 0 {
			if currentPrice < pdZone.Equilibrium {
				// Discount Range -> Bullish OTE
				oteEntry := low + rng*0.618
				sl := low * 0.995
				risk := math.Max(0.01, oteEntry-sl)
				tp1 := high
				tp2 := high + rng*0.272
				setups = append(setups, models.SmcSetup{
					ID:               "SETUP-OTE-LONG",
					Name:             "Discount Dealing Range OTE Long",
					StrategyType:     "PREMIUM_DISCOUNT_OTE",
					Direction:        "bullish",
					EntryPrice:       round2(oteEntry),
					StopLoss:         round2(sl),
					Target1:          round2(tp1),
					Target2:          round2(tp2),
					RiskReward:       round2((tp1 - oteEntry) / risk),
					Conviction:       90,
					CandleIndex:      lastIdx,
					FormationTime:    lastCandle.OpenTime - 60000,
					ConfirmationTime: lastCandle.OpenTime,
					Explanation:      "Optimal trade entry at 61.8% deep discount Fibonacci equilibrium retracement.",
				})
			} else {
				// Premium Range -> Bearish OTE
				oteEntry := high - rng*0.618
				sl := high * 1.005
				risk := math.Max(0.01, sl-oteEntry)
				tp1 := low
				tp2 := low - rng*0.272
				setups = append(setups, models.SmcSetup{
					ID:               "SETUP-OTE-SHORT",
					Name:             "Premium Dealing Range OTE Short",
					StrategyType:     "PREMIUM_DISCOUNT_OTE",
					Direction:        "bearish",
					EntryPrice:       round2(oteEntry),
					StopLoss:         round2(sl),
					Target1:          round2(tp1),
					Target2:          round2(tp2),
					RiskReward:       round2((oteEntry - tp1) / risk),
					Conviction:       90,
					CandleIndex:      lastIdx,
					FormationTime:    lastCandle.OpenTime - 60000,
					ConfirmationTime: lastCandle.OpenTime,
					Explanation:      "Optimal trade entry at 61.8% premium Fibonacci equilibrium exhaustion zone.",
				})
			}
		}
	}

	return setups
}

func findLastOpposingCandle(candles []models.Candle, startIdx int, isBullishSearch bool) *models.Candle {
	for i := startIdx; i >= 1; i-- {
		c := candles[i]
		isBull := c.Close > c.Open
		if isBull == isBullishSearch {
			return &c
		}
	}
	return nil
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
