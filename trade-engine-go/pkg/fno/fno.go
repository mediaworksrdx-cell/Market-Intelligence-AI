package fno

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/marketintelligence/tradeengine/pkg/config"
	"github.com/marketintelligence/tradeengine/pkg/models"
)

type Engine struct {
	mu         sync.RWMutex
	quoteCache map[string]cachedQuote
	chainCache map[string]cachedChain
	client     *http.Client
}

type cachedQuote struct {
	data      models.FnoQuoteDto
	timestamp time.Time
}

type cachedChain struct {
	data      models.FnoChainDto
	timestamp time.Time
}

func NewEngine() *Engine {
	return &Engine{
		quoteCache: make(map[string]cachedQuote),
		chainCache: make(map[string]cachedChain),
		client: &http.Client{
			Timeout: 4 * time.Second,
		},
	}
}

func (e *Engine) GetStatus() models.FnoStatusDto {
	cfg := config.GetConfig()
	key := cfg.TwelveDataFnoKey
	preview := "Not Configured"
	if len(key) >= 8 {
		preview = fmt.Sprintf("%s...%s", key[:4], key[len(key)-4:])
	}

	return models.FnoStatusDto{
		Engine:              "TradeEngine-Go-Fno",
		IsIsolated:          true,
		Plan:                cfg.TwelveDataFnoPlan,
		IsVentureReady:      key != "",
		HasDedicatedKey:     key != "",
		ActiveKeyPreview:    preview,
		CallsPerMinuteLimit: 600,
		Status:              "ONLINE",
	}
}

func (e *Engine) GetQuote(symbol string, liveTicks map[string]models.LivePrice) models.FnoQuoteDto {
	symUpper := strings.ToUpper(strings.TrimSpace(symbol))

	e.mu.RLock()
	cached, ok := e.quoteCache[symUpper]
	e.mu.RUnlock()

	if ok && time.Since(cached.timestamp) < 2*time.Second {
		return cached.data
	}

	nowMs := time.Now().UnixMilli()

	// 1. Check Live Kite Ticks
	if liveTicks != nil {
		for _, tick := range liveTicks {
			s := strings.ToUpper(tick.Symbol)
			clean := strings.TrimSuffix(s, ".NS")
			if s == symUpper || clean == symUpper ||
				(symUpper == "NIFTY" && strings.Contains(s, "NIFTY 50")) ||
				(symUpper == "BANKNIFTY" && strings.Contains(s, "BANK")) {
				q := models.FnoQuoteDto{
					Symbol:        symUpper,
					Price:         round2(tick.LTP),
					Change:        round2(tick.Change),
					ChangePercent: round2(tick.ChangePercent),
					Timestamp:     tick.Timestamp,
					Source:        "trade-engine-kite",
				}
				e.setQuoteCache(symUpper, q)
				return q
			}
		}
	}

	// 2. Twelve Data Query for US symbols
	cfg := config.GetConfig()
	if cfg.TwelveDataFnoKey != "" && isUsSymbol(symUpper) {
		q, err := e.fetchTwelveDataQuote(symUpper, cfg.TwelveDataFnoKey)
		if err == nil && q.Price > 0 {
			e.setQuoteCache(symUpper, q)
			return q
		}
	}

	// 3. Yahoo Finance Fallback
	yQuote, err := e.fetchYahooQuote(symUpper)
	if err == nil && yQuote.Price > 0 {
		e.setQuoteCache(symUpper, yQuote)
		return yQuote
	}

	// 4. Default Baseline
	baseline := getDefaultPrice(symUpper)
	q := models.FnoQuoteDto{
		Symbol:        symUpper,
		Price:         baseline,
		Change:        0.0,
		ChangePercent: 0.0,
		Timestamp:     nowMs,
		Source:        "trade-engine-baseline",
	}
	e.setQuoteCache(symUpper, q)
	return q
}

func (e *Engine) GetChain(symbol string, expiry string, liveTicks map[string]models.LivePrice) models.FnoChainDto {
	symUpper := strings.ToUpper(strings.TrimSpace(symbol))
	exp := expiry
	if exp == "" {
		exp = "29 OCT 2026"
	}

	cacheKey := fmt.Sprintf("%s:%s", symUpper, exp)
	e.mu.RLock()
	cached, ok := e.chainCache[cacheKey]
	e.mu.RUnlock()

	if ok && time.Since(cached.timestamp) < 3*time.Second {
		return cached.data
	}

	quote := e.GetQuote(symUpper, liveTicks)
	spot := quote.Price

	step := getStrikeStep(symUpper, spot)
	atmStrike := math.Round(spot/step) * step
	lotSize := getLotSize(symUpper, spot)

	ivBase := 16.5
	if strings.Contains(symUpper, "NIFTY") {
		ivBase = 13.5
	}
	daysToExpiry := 7.0

	var strikes []models.FnoStrikeDto
	var totalCallOI, totalPutOI, totalCallVol, totalPutVol int64

	for i := -10; i <= 10; i++ {
		k := atmStrike + float64(i)*step
		isATM := k == atmStrike
		d := (k - spot) / spot

		var callLTP, putLTP float64
		if spot > k {
			callLTP = math.Max(0.05, (spot-k)+5.0*math.Exp(-math.Abs(d)*4))
		} else {
			callLTP = math.Max(0.05, 5.0*math.Exp(-math.Abs(d)*6))
		}

		if k > spot {
			putLTP = math.Max(0.05, (k-spot)+5.0*math.Exp(-math.Abs(d)*4))
		} else {
			putLTP = math.Max(0.05, 5.0*math.Exp(-math.Abs(d)*6))
		}

		callOI := int64(15000.0*math.Exp(-math.Abs(d)*8)) + ifThenElseInt64(i == 2, 35000, 0)
		putOI := int64(15000.0*math.Exp(-math.Abs(d)*8)) + ifThenElseInt64(i == -2, 42000, 0)
		callVol := int64(float64(callOI) * 0.35)
		putVol := int64(float64(putOI) * 0.38)

		totalCallOI += callOI
		totalPutOI += putOI
		totalCallVol += callVol
		totalPutVol += putVol

		greeks := calculateGreeks(spot, k, daysToExpiry, ivBase)

		strikes = append(strikes, models.FnoStrikeDto{
			Strike: k,
			Call: models.FnoContractDto{
				Strike:            k,
				Type:              "CE",
				LTP:               round2(callLTP),
				Change:            0.0,
				ChangePct:         0.0,
				Bid:               math.Max(0.01, round2(callLTP-0.10)),
				Ask:               round2(callLTP + 0.10),
				Volume:            callVol,
				OpenInterest:      callOI,
				ImpliedVolatility: ivBase,
				Delta:             greeks.callDelta,
				Gamma:             greeks.gamma,
				Theta:             greeks.thetaCall,
				Vega:              greeks.vega,
				IsITM:             spot > k,
				IsATM:             isATM,
				IsOTM:             spot <= k,
			},
			Put: models.FnoContractDto{
				Strike:            k,
				Type:              "PE",
				LTP:               round2(putLTP),
				Change:            0.0,
				ChangePct:         0.0,
				Bid:               math.Max(0.01, round2(putLTP-0.10)),
				Ask:               round2(putLTP + 0.10),
				Volume:            putVol,
				OpenInterest:      putOI,
				ImpliedVolatility: ivBase + 1.2,
				Delta:             greeks.putDelta,
				Gamma:             greeks.gamma,
				Theta:             greeks.thetaPut,
				Vega:              greeks.vega,
				IsITM:             spot < k,
				IsATM:             isATM,
				IsOTM:             spot >= k,
			},
			IsATM: isATM,
		})
	}

	pcr := 1.0
	if totalCallOI > 0 {
		pcr = float64(totalPutOI) / float64(totalCallOI)
	}

	chain := models.FnoChainDto{
		UnderlyingSymbol: symUpper,
		SpotPrice:        spot,
		Expiry:           exp,
		LotSize:          lotSize,
		Strikes:          strikes,
		TotalCallOI:      totalCallOI,
		TotalPutOI:       totalPutOI,
		TotalCallVolume:  totalCallVol,
		TotalPutVolume:   totalPutVol,
		PCR:              round2(pcr),
		MaxPain:          atmStrike,
		Timestamp:        time.Now().UTC().Format(time.RFC3339),
		Source:           quote.Source,
	}

	e.mu.Lock()
	e.chainCache[cacheKey] = cachedChain{
		data:      chain,
		timestamp: time.Now(),
	}
	e.mu.Unlock()

	return chain
}

func (e *Engine) setQuoteCache(symbol string, q models.FnoQuoteDto) {
	e.mu.Lock()
	e.quoteCache[symbol] = cachedQuote{
		data:      q,
		timestamp: time.Now(),
	}
	e.mu.Unlock()
}

func (e *Engine) fetchTwelveDataQuote(symbol, apiKey string) (models.FnoQuoteDto, error) {
	url := fmt.Sprintf("https://api.twelvedata.com/quote?symbol=%s&apikey=%s", symbol, apiKey)
	resp, err := e.client.Get(url)
	if err != nil {
		return models.FnoQuoteDto{}, err
	}
	defer resp.Body.Close()

	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return models.FnoQuoteDto{}, err
	}

	closeStr, _ := data["close"].(string)
	if closeStr == "" {
		return models.FnoQuoteDto{}, fmt.Errorf("no close price")
	}

	var p, chg, pct float64
	fmt.Sscanf(closeStr, "%f", &p)
	if chgStr, ok := data["change"].(string); ok {
		fmt.Sscanf(chgStr, "%f", &chg)
	}
	if pctStr, ok := data["percent_change"].(string); ok {
		fmt.Sscanf(pctStr, "%f", &pct)
	}

	return models.FnoQuoteDto{
		Symbol:        symbol,
		Price:         round2(p),
		Change:        round2(chg),
		ChangePercent: round2(pct),
		Timestamp:     time.Now().UnixMilli(),
		Source:        "trade-engine-twelvedata",
	}, nil
}

func (e *Engine) fetchYahooQuote(symbol string) (models.FnoQuoteDto, error) {
	ySym := symbol
	switch symbol {
	case "SPX":
		ySym = "^GSPC"
	case "NDX":
		ySym = "^NDX"
	case "DJI":
		ySym = "^DJI"
	case "VIX":
		ySym = "^VIX"
	case "NIFTY", "NIFTY50":
		ySym = "^NSEI"
	case "BANKNIFTY":
		ySym = "^NSEBANK"
	}

	url := fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s?interval=1d&range=1d", ySym)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := e.client.Do(req)
	if err != nil {
		return models.FnoQuoteDto{}, err
	}
	defer resp.Body.Close()

	var res struct {
		Chart struct {
			Result []struct {
				Meta struct {
					RegularMarketPrice float64 `json:"regularMarketPrice"`
					ChartPreviousClose float64 `json:"chartPreviousClose"`
				} `json:"meta"`
			} `json:"result"`
		} `json:"chart"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return models.FnoQuoteDto{}, err
	}

	if len(res.Chart.Result) == 0 {
		return models.FnoQuoteDto{}, fmt.Errorf("empty result")
	}

	meta := res.Chart.Result[0].Meta
	p := meta.RegularMarketPrice
	prev := meta.ChartPreviousClose
	if prev <= 0 {
		prev = p
	}
	chg := p - prev
	pct := (chg / prev) * 100.0

	return models.FnoQuoteDto{
		Symbol:        symbol,
		Price:         round2(p),
		Change:        round2(chg),
		ChangePercent: round2(pct),
		Timestamp:     time.Now().UnixMilli(),
		Source:        "yahoo-fno-fallback",
	}, nil
}

// Black-Scholes Greeks Math
type greeksResult struct {
	callDelta float64
	putDelta  float64
	gamma     float64
	thetaCall float64
	thetaPut  float64
	vega      float64
}

func calculateGreeks(s, k, tDays, ivPct float64) greeksResult {
	t := math.Max(1.0/365.0, tDays/365.0)
	sigma := math.Max(0.05, ivPct/100.0)
	r := 0.065

	d1 := (math.Log(s/k) + (r+0.5*sigma*sigma)*t) / (sigma * math.Sqrt(t))
	d2 := d1 - sigma*math.Sqrt(t)

	nd1 := cdf(d1)
	nd2 := cdf(d2)
	npd1 := pdf(d1)

	callDelta := nd1
	putDelta := nd1 - 1.0
	gamma := npd1 / (s * sigma * math.Sqrt(t))
	vega := (s * math.Sqrt(t) * npd1) / 100.0

	thetaCall := (-(s*npd1*sigma)/(2.0*math.Sqrt(t)) - r*k*math.Exp(-r*t)*nd2) / 365.0
	thetaPut := (-(s*npd1*sigma)/(2.0*math.Sqrt(t)) + r*k*math.Exp(-r*t)*(1.0-nd2)) / 365.0

	return greeksResult{
		callDelta: round3(callDelta),
		putDelta:  round3(putDelta),
		gamma:     round4(gamma),
		thetaCall: round3(thetaCall),
		thetaPut:  round3(thetaPut),
		vega:      round3(vega),
	}
}

func cdf(x float64) float64 {
	a1 := 0.254829592
	a2 := -0.284496736
	a3 := 1.421413741
	a4 := -1.453152027
	a5 := 1.061405429
	p := 0.3275911

	sign := 1.0
	if x < 0 {
		sign = -1.0
	}
	absX := math.Abs(x) / math.Sqrt(2.0)
	t := 1.0 / (1.0 + p*absX)
	erf := 1.0 - (((((a5*t+a4)*t)+a3)*t+a2)*t+a1)*t*math.Exp(-absX*absX)
	return 0.5 * (1.0 + sign*erf)
}

func pdf(x float64) float64 {
	return (1.0 / math.Sqrt(2.0*math.Pi)) * math.Exp(-0.5*x*x)
}

func getStrikeStep(symbol string, spot float64) float64 {
	switch symbol {
	case "NIFTY", "NIFTY 50", "NIFTY50", "FINNIFTY":
		return 50.0
	case "BANKNIFTY", "BANK NIFTY", "NIFTY BANK":
		return 100.0
	case "SPX", "NDX":
		return 25.0
	}
	if spot >= 10000 {
		return 100.0
	} else if spot >= 2000 {
		return 50.0
	} else if spot >= 500 {
		return 10.0
	} else if spot >= 100 {
		return 5.0
	} else if spot >= 50 {
		return 2.5
	}
	return 1.0
}

func getLotSize(symbol string, spot float64) int {
	switch symbol {
	case "NIFTY", "NIFTY 50", "NIFTY50":
		return 75
	case "BANKNIFTY", "BANK NIFTY", "NIFTY BANK":
		return 30
	case "FINNIFTY":
		return 65
	case "SPX", "NDX":
		return 100
	}
	if spot < 1000 {
		return 100
	}
	return 50
}

func isUsSymbol(sym string) bool {
	switch sym {
	case "SPX", "NDX", "DJI", "VIX", "AAPL", "NVDA", "MSFT", "TSLA", "META", "AMZN", "GOOGL":
		return true
	}
	return false
}

func getDefaultPrice(sym string) float64 {
	switch sym {
	case "NIFTY", "NIFTY 50":
		return 22960.75
	case "BANKNIFTY", "BANK NIFTY":
		return 55551.60
	case "FINNIFTY":
		return 25196.60
	case "SPX":
		return 5890.75
	case "NDX":
		return 20520.40
	case "DJI":
		return 42800.00
	case "VIX":
		return 14.50
	case "AAPL":
		return 344.63
	case "NVDA":
		return 204.64
	case "MSFT":
		return 521.91
	case "TSLA":
		return 399.81
	case "META":
		return 614.99
	case "AMZN":
		return 240.35
	case "GOOGL":
		return 279.84
	}
	return 100.0
}

func ifThenElseInt64(cond bool, a, b int64) int64 {
	if cond {
		return a
	}
	return b
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
