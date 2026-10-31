package smc

import (
	"testing"
	"time"

	"github.com/marketintelligence/tradeengine/pkg/models"
)

func TestBullishFVGConsequentEncroachment(t *testing.T) {
	engine := NewEngine()
	now := time.Now().UnixMilli()
	step := int64(60000)

	candles := []models.Candle{
		{Symbol: "SPX", Timeframe: "1m", OpenTime: now, Open: 100.0, High: 105.0, Low: 99.0, Close: 104.0, Volume: 100.0, CloseTime: now + step, IsClosed: true},
		{Symbol: "SPX", Timeframe: "1m", OpenTime: now + step, Open: 104.0, High: 120.0, Low: 103.5, Close: 118.0, Volume: 200.0, CloseTime: now + 2*step, IsClosed: true},
		{Symbol: "SPX", Timeframe: "1m", OpenTime: now + 2*step, Open: 118.0, High: 125.0, Low: 110.0, Close: 122.0, Volume: 150.0, CloseTime: now + 3*step, IsClosed: true},
	}

	res := engine.Analyze(candles)
	if len(res.FairValueGaps) == 0 {
		t.Fatalf("Expected at least 1 FVG, got 0")
	}

	fvg := res.FairValueGaps[0]
	if fvg.Direction != models.DirectionBullish {
		t.Errorf("Expected Bullish FVG, got %v", fvg.Direction)
	}
	if fvg.Top != 110.0 {
		t.Errorf("Expected top 110.0, got %v", fvg.Top)
	}
	if fvg.Bottom != 105.0 {
		t.Errorf("Expected bottom 105.0, got %v", fvg.Bottom)
	}
	if fvg.CEPrice != 107.5 {
		t.Errorf("Expected 50%% Consequent Encroachment at 107.5, got %v", fvg.CEPrice)
	}
}

func TestSMCAnalysisWithSufficientCandles(t *testing.T) {
	engine := NewEngine()
	now := time.Now().UnixMilli()
	step := int64(60000)

	var candles []models.Candle
	for i := 0; i < 40; i++ {
		p := 100.0 + float64(i%7)*2.5
		candles = append(candles, models.Candle{
			Symbol:    "NIFTY",
			Timeframe: "1m",
			OpenTime:  now + int64(i)*step,
			Open:      p,
			High:      p + 4.0,
			Low:       p - 2.0,
			Close:     p + 1.5,
			Volume:    1000.0,
			CloseTime: now + int64(i+1)*step,
			IsClosed:  true,
		})
	}

	res := engine.Analyze(candles)
	if res.Bias == "" {
		t.Errorf("Expected valid market bias, got empty")
	}
	if len(res.SwingPoints) == 0 {
		t.Errorf("Expected swing points to be detected")
	}
}
