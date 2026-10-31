package service

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/marketintelligence/tradeengine/pkg/models"
)

type CandleService struct {
	mu      sync.RWMutex
	candles map[string][]models.Candle // key: symbol:timeframe
}

func NewCandleService() *CandleService {
	return &CandleService{
		candles: make(map[string][]models.Candle),
	}
}

func (s *CandleService) GetCandles(symbol, timeframe string) []models.Candle {
	key := fmt.Sprintf("%s:%s", strings.ToUpper(symbol), strings.ToUpper(timeframe))
	s.mu.RLock()
	c, ok := s.candles[key]
	s.mu.RUnlock()

	if ok && len(c) >= 10 {
		return c
	}

	// Generate baseline candles if not enough history
	base := getSymbolBasePrice(symbol)
	return GenerateFallbackCandles(symbol, timeframe, base)
}

func (s *CandleService) ProcessTick(symbol string, price float64, volume float64, ts int64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	timeframes := []string{"1m", "5m", "15m", "1H", "1D"}
	for _, tf := range timeframes {
		key := fmt.Sprintf("%s:%s", strings.ToUpper(symbol), strings.ToUpper(tf))
		list := s.candles[key]
		duration := getDurationForTimeframe(tf)
		bucket := ts - (ts % duration.Milliseconds())

		if len(list) == 0 || list[len(list)-1].OpenTime != bucket {
			newCandle := models.Candle{
				Symbol:    symbol,
				Timeframe: tf,
				OpenTime:  bucket,
				Open:      price,
				High:      price,
				Low:       price,
				Close:     price,
				Volume:    volume,
				CloseTime: bucket + duration.Milliseconds(),
				IsClosed:  false,
			}
			if len(list) >= 500 {
				list = list[1:]
			}
			s.candles[key] = append(list, newCandle)
		} else {
			last := &list[len(list)-1]
			if price > last.High {
				last.High = price
			}
			if price < last.Low {
				last.Low = price
			}
			last.Close = price
			last.Volume += volume
		}
	}
}

func GenerateFallbackCandles(symbol, timeframe string, basePrice float64) []models.Candle {
	now := time.Now().UnixMilli()
	duration := getDurationForTimeframe(timeframe).Milliseconds()
	count := 120

	candles := make([]models.Candle, count)
	current := basePrice
	r := rand.New(rand.NewSource(time.Now().UnixNano()))

	for i := count - 1; i >= 0; i-- {
		openTime := now - int64(i)*duration
		pct := (r.Float64() - 0.495) * 0.015
		next := current * (1.0 + pct)
		high := math.Max(current, next) + (r.Float64() * current * 0.005)
		low := math.Min(current, next) - (r.Float64() * current * 0.005)
		vol := 1000.0 + r.Float64()*5000.0

		candles[count-1-i] = models.Candle{
			Symbol:    symbol,
			Timeframe: timeframe,
			OpenTime:  openTime,
			Open:      round2(current),
			High:      round2(high),
			Low:       round2(low),
			Close:     round2(next),
			Volume:    round2(vol),
			CloseTime: openTime + duration,
			IsClosed:  i > 0,
		}
		current = next
	}

	return candles
}

func getDurationForTimeframe(tf string) time.Duration {
	switch strings.ToUpper(tf) {
	case "1M":
		return time.Minute
	case "5M":
		return 5 * time.Minute
	case "15M":
		return 15 * time.Minute
	case "1H":
		return time.Hour
	case "4H":
		return 4 * time.Hour
	case "1D":
		return 24 * time.Hour
	default:
		return time.Hour
	}
}

func getSymbolBasePrice(sym string) float64 {
	s := strings.ToUpper(sym)
	switch {
	case strings.Contains(s, "BTC"):
		return 83651.0
	case strings.Contains(s, "ETH"):
		return 2687.50
	case strings.Contains(s, "SOL"):
		return 103.50
	case strings.Contains(s, "NIFTY"):
		return 22960.75
	case strings.Contains(s, "BANKNIFTY"):
		return 55551.60
	case strings.Contains(s, "FINNIFTY"):
		return 25196.60
	case s == "SPX":
		return 5890.75
	case s == "NDX":
		return 20520.40
	case s == "DJI":
		return 42800.00
	case s == "AAPL":
		return 344.63
	case s == "NVDA":
		return 204.64
	case s == "MSFT":
		return 521.91
	case s == "TSLA":
		return 399.81
	case s == "META":
		return 614.99
	default:
		return 150.0
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
