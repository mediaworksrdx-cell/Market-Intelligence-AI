package fno

import (
	"math"
	"testing"
)

func TestBlackScholesGreeks(t *testing.T) {
	spot := 23000.0
	strike := 23000.0 // ATM
	tDays := 7.0
	iv := 14.0

	greeks := calculateGreeks(spot, strike, tDays, iv)

	// ATM call delta should be around 0.50 (+/- 0.05)
	if math.Abs(greeks.callDelta-0.51) > 0.08 {
		t.Errorf("Expected ATM call delta ~0.50, got %.3f", greeks.callDelta)
	}

	// ATM put delta should be callDelta - 1 (~ -0.49)
	if math.Abs(greeks.putDelta-(-0.49)) > 0.08 {
		t.Errorf("Expected ATM put delta ~ -0.50, got %.3f", greeks.putDelta)
	}

	// Gamma should be strictly positive
	if greeks.gamma <= 0 {
		t.Errorf("Expected positive gamma, got %.6f", greeks.gamma)
	}

	// Vega should be strictly positive
	if greeks.vega <= 0 {
		t.Errorf("Expected positive vega, got %.3f", greeks.vega)
	}

	// Theta should be negative for buyers
	if greeks.thetaCall >= 0 {
		t.Errorf("Expected negative call theta, got %.3f", greeks.thetaCall)
	}
}

func TestOptionChainStrikeSteps(t *testing.T) {
	engine := NewEngine()
	chainNifty := engine.GetChain("NIFTY", "29 OCT 2026", nil)
	if chainNifty.LotSize != 75 {
		t.Errorf("Expected NIFTY lot size 75, got %d", chainNifty.LotSize)
	}

	chainBankNifty := engine.GetChain("BANKNIFTY", "29 OCT 2026", nil)
	if chainBankNifty.LotSize != 30 {
		t.Errorf("Expected BANKNIFTY lot size 30, got %d", chainBankNifty.LotSize)
	}
}
