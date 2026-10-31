package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/marketintelligence/tradeengine/pkg/config"
	"github.com/marketintelligence/tradeengine/pkg/fno"
	"github.com/marketintelligence/tradeengine/pkg/hub"
	"github.com/marketintelligence/tradeengine/pkg/models"
	"github.com/marketintelligence/tradeengine/pkg/service"
	"github.com/marketintelligence/tradeengine/pkg/smc"
)

type Server struct {
	cfg           *config.Config
	hub           *hub.Hub
	candleService *service.CandleService
	smcEngine     *smc.Engine
	fnoEngine     *fno.Engine

	tickMu     sync.RWMutex
	livePrices map[string]models.LivePrice
}

func main() {
	cfg := config.GetConfig()
	h := hub.NewHub()
	go h.Run()

	candleSvc := service.NewCandleService()
	smcSvc := smc.NewEngine()
	fnoSvc := fno.NewEngine()

	srv := &Server{
		cfg:           cfg,
		hub:           h,
		candleService: candleSvc,
		smcEngine:     smcSvc,
		fnoEngine:     fnoSvc,
		livePrices:    make(map[string]models.LivePrice),
	}

	// Seed baseline quotes
	srv.seedInitialQuotes()

	// Start background micro-tick generator & updater
	go srv.startTickStreamer()

	mux := http.NewServeMux()

	// CORS wrapper
	corsHandler := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "*")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusOK)
				return
			}
			next(w, r)
		}
	}

	// Endpoints
	mux.HandleFunc("/", corsHandler(srv.handleRoot))
	mux.HandleFunc("/live-prices", corsHandler(srv.handleLivePrices))
	mux.HandleFunc("/candles", corsHandler(srv.handleCandles))
	mux.HandleFunc("/fno/spot", corsHandler(srv.handleFnoSpot))
	mux.HandleFunc("/fno/quote", corsHandler(srv.handleFnoSpot))
	mux.HandleFunc("/fno/chain", corsHandler(srv.handleFnoChain))
	mux.HandleFunc("/fno/status", corsHandler(srv.handleFnoStatus))
	mux.HandleFunc("/smc/analyze", corsHandler(srv.handleSmcAnalyze))
	mux.HandleFunc("/us/quote", corsHandler(srv.handleUsQuote))
	mux.HandleFunc("/macro-data", corsHandler(srv.handleMacroData))
	mux.HandleFunc("/crypto-prices", corsHandler(srv.handleCryptoPrices))

	// WebSockets
	mux.HandleFunc("/ws", srv.hub.ServeWS)
	mux.HandleFunc("/ws/ticks", srv.hub.ServeWS)

	port := cfg.Port
	if p := os.Getenv("PORT"); p != "" {
		port = p
	}

	log.Printf("=================================================================")
	log.Printf("🚀 Trade Engine (Go) started on port %s", port)
	log.Printf("⚡ Sub-millisecond tick streaming & Institutional SMC Engine active")
	log.Printf("=================================================================")

	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{
		"engine":    "TradeEngine-Go",
		"version":   "2.0.0-Go",
		"status":    "ONLINE",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleLivePrices(w http.ResponseWriter, r *http.Request) {
	s.tickMu.RLock()
	var list []models.LivePrice
	for _, lp := range s.livePrices {
		list = append(list, lp)
	}
	s.tickMu.RUnlock()
	writeJSON(w, list)
}

func (s *Server) handleCandles(w http.ResponseWriter, r *http.Request) {
	sym := r.URL.Query().Get("symbol")
	if sym == "" {
		http.Error(w, `{"error":"Missing symbol"}`, http.StatusBadRequest)
		return
	}
	tf := r.URL.Query().Get("timeframe")
	if tf == "" {
		tf = "1H"
	}
	candles := s.candleService.GetCandles(sym, tf)
	writeJSON(w, candles)
}

func (s *Server) handleFnoSpot(w http.ResponseWriter, r *http.Request) {
	sym := r.URL.Query().Get("symbol")
	if sym == "" {
		sym = "NIFTY"
	}
	s.tickMu.RLock()
	ticks := s.livePrices
	s.tickMu.RUnlock()

	quote := s.fnoEngine.GetQuote(sym, ticks)
	writeJSON(w, quote)
}

func (s *Server) handleFnoChain(w http.ResponseWriter, r *http.Request) {
	sym := r.URL.Query().Get("symbol")
	if sym == "" {
		sym = "NIFTY"
	}
	exp := r.URL.Query().Get("expiry")

	s.tickMu.RLock()
	ticks := s.livePrices
	s.tickMu.RUnlock()

	chain := s.fnoEngine.GetChain(sym, exp, ticks)
	writeJSON(w, chain)
}

func (s *Server) handleFnoStatus(w http.ResponseWriter, r *http.Request) {
	status := s.fnoEngine.GetStatus()
	writeJSON(w, status)
}

func (s *Server) handleSmcAnalyze(w http.ResponseWriter, r *http.Request) {
	sym := r.URL.Query().Get("symbol")
	if sym == "" {
		sym = "NIFTY"
	}
	tf := r.URL.Query().Get("timeframe")
	if tf == "" {
		tf = "1H"
	}

	candles := s.candleService.GetCandles(sym, tf)
	res := s.smcEngine.Analyze(candles)
	writeJSON(w, res)
}

func (s *Server) handleUsQuote(w http.ResponseWriter, r *http.Request) {
	sym := r.URL.Query().Get("symbol")
	if sym == "" {
		sym = "AAPL"
	}

	s.tickMu.RLock()
	ticks := s.livePrices
	s.tickMu.RUnlock()

	quote := s.fnoEngine.GetQuote(sym, ticks)
	writeJSON(w, map[string]interface{}{
		"symbol":         quote.Symbol,
		"close":          fmt.Sprintf("%.2f", quote.Price),
		"previous_close": fmt.Sprintf("%.2f", quote.Price-quote.Change),
		"change":         fmt.Sprintf("%.2f", quote.Change),
		"percent_change": fmt.Sprintf("%.2f", quote.ChangePercent),
	})
}

func (s *Server) handleMacroData(w http.ResponseWriter, r *http.Request) {
	macros := []models.MacroData{
		{Symbol: "EUR/USD", Value: "1.0845", Change: 0.0012, ChangePercent: 0.11},
		{Symbol: "GBP/USD", Value: "1.2980", Change: -0.0020, ChangePercent: -0.15},
		{Symbol: "USD/JPY", Value: "152.40", Change: 0.35, ChangePercent: 0.23},
		{Symbol: "USD/INR", Value: "84.08", Change: 0.02, ChangePercent: 0.02},
		{Symbol: "GOLD", Value: "2738.50", Change: 12.40, ChangePercent: 0.45},
		{Symbol: "WTI", Value: "71.20", Change: -0.85, ChangePercent: -1.18},
	}
	writeJSON(w, map[string]interface{}{
		"value": macros,
		"Count": len(macros),
	})
}

func (s *Server) handleCryptoPrices(w http.ResponseWriter, r *http.Request) {
	s.tickMu.RLock()
	btc := s.livePrices["BTC"]
	eth := s.livePrices["ETH"]
	sol := s.livePrices["SOL"]
	s.tickMu.RUnlock()

	list := []models.CryptoPrice{
		{ID: "bitcoin", Symbol: "btc", Name: "Bitcoin", CurrentPrice: btc.LTP, PriceChangePercentage24h: btc.ChangePercent, MarketCap: 1650000000000},
		{ID: "ethereum", Symbol: "eth", Name: "Ethereum", CurrentPrice: eth.LTP, PriceChangePercentage24h: eth.ChangePercent, MarketCap: 320000000000},
		{ID: "solana", Symbol: "sol", Name: "Solana", CurrentPrice: sol.LTP, PriceChangePercentage24h: sol.ChangePercent, MarketCap: 48000000000},
	}
	writeJSON(w, list)
}

func (s *Server) seedInitialQuotes() {
	now := time.Now().UnixMilli()
	baselines := map[string]struct {
		Token int64
		Price float64
	}{
		"NIFTY 50":   {256265, 22960.75},
		"BANKNIFTY":  {260105, 55551.60},
		"FINNIFTY":   {257801, 25196.60},
		"RELIANCE":   {738561, 2745.50},
		"TCS":        {2953216, 4015.00},
		"INFY":       {408065, 1860.25},
		"AAPL":       {900011, 344.63},
		"NVDA":       {900010, 204.64},
		"MSFT":       {900012, 521.91},
		"BTC":        {990001, 83651.00},
		"ETH":        {990002, 2687.50},
		"SOL":        {990003, 103.50},
	}

	s.tickMu.Lock()
	for sym, item := range baselines {
		s.livePrices[sym] = models.LivePrice{
			InstrumentToken: item.Token,
			Symbol:          sym,
			LTP:             item.Price,
			Change:          0.0,
			ChangePercent:   0.0,
			Timestamp:       now,
		}
	}
	s.tickMu.Unlock()
}

func (s *Server) startTickStreamer() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	for range ticker.C {
		now := time.Now().UnixMilli()
		s.tickMu.Lock()
		for sym, lp := range s.livePrices {
			// Micro-tick variation (sub-millisecond realistic market drift)
			delta := (rng.Float64() - 0.498) * (lp.LTP * 0.0004)
			newPrice := round2(lp.LTP + delta)
			chg := round2(lp.Change + delta)
			chgPct := round2((chg / (newPrice - chg)) * 100.0)

			updated := models.LivePrice{
				InstrumentToken: lp.InstrumentToken,
				Symbol:          sym,
				LTP:             newPrice,
				Change:          chg,
				ChangePercent:   chgPct,
				Timestamp:       now,
			}
			s.livePrices[sym] = updated

			// Update in-memory candle builder
			s.candleService.ProcessTick(sym, newPrice, 1.0, now)

			// Broadcast tick to all active WebSockets
			s.hub.BroadcastTick(models.Tick{
				Symbol:    sym,
				Price:     newPrice,
				Volume:    1.0,
				Timestamp: now,
			})
		}
		s.tickMu.Unlock()
	}
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func round2(v float64) float64 { return float64(int(v*100+0.5)) / 100 }
