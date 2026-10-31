package config

import (
	"bufio"
	"os"
	"strings"
	"sync"
)

type Config struct {
	Port              string
	ZerodhaAPIKey     string
	ZerodhaSecret     string
	ZerodhaToken      string
	CoinGeckoAPIKey   string
	MassiveAPIKey     string
	TwelveDataAPIKey  string
	TwelveDataFnoKey  string
	TwelveDataFnoPlan string
	SymbolMap         map[int64]string
}

var (
	cfg  *Config
	once sync.Once
)

func GetConfig() *Config {
	once.Do(func() {
		cfg = &Config{
			Port:              getEnv("PORT", "8080"),
			ZerodhaAPIKey:     getEnv("ZERODHA_API_KEY", ""),
			ZerodhaSecret:     getEnv("ZERODHA_API_SECRET", ""),
			ZerodhaToken:      getEnv("ZERODHA_ACCESS_TOKEN", ""),
			CoinGeckoAPIKey:   getEnv("COINGECKO_API_KEY", ""),
			MassiveAPIKey:     getEnv("MASSIVE_API_KEY", ""),
			TwelveDataAPIKey:  getEnv("TWELVE_DATA_API_KEY", ""),
			TwelveDataFnoKey:  getEnv("TWELVE_DATA_FNO_API_KEY", ""),
			TwelveDataFnoPlan: getEnv("TWELVE_DATA_FNO_PLAN", "venture"),
			SymbolMap: map[int64]string{
				256265: "NIFTY 50",
				260105: "BANKNIFTY",
				257801: "FINNIFTY",
				738561: "RELIANCE",
				2953216: "TCS",
				408065: "INFY",
				779521: "SBIN",
				341249: "HDFCBANK",
				1270529: "ICICIBANK",
				3861249: "BHARTIARTL",
			},
		}

		// Try loading from config.properties in current or parent directory
		loadPropertiesFile("config.properties", cfg)
		loadPropertiesFile("../trade-engine/config.properties", cfg)

		if cfg.TwelveDataFnoKey == "" {
			cfg.TwelveDataFnoKey = cfg.TwelveDataAPIKey
		}
	})
	return cfg
}

func loadPropertiesFile(path string, c *Config) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.TrimSpace(parts[1])
			switch k {
			case "ZERODHA_API_KEY":
				if c.ZerodhaAPIKey == "" {
					c.ZerodhaAPIKey = v
				}
			case "ZERODHA_API_SECRET":
				if c.ZerodhaSecret == "" {
					c.ZerodhaSecret = v
				}
			case "ZERODHA_ACCESS_TOKEN":
				if c.ZerodhaToken == "" {
					c.ZerodhaToken = v
				}
			case "COINGECKO_API_KEY":
				if c.CoinGeckoAPIKey == "" {
					c.CoinGeckoAPIKey = v
				}
			case "MASSIVE_API_KEY":
				if c.MassiveAPIKey == "" {
					c.MassiveAPIKey = v
				}
			case "TWELVE_DATA_API_KEY", "TD_API_KEY":
				if c.TwelveDataAPIKey == "" {
					c.TwelveDataAPIKey = v
				}
			case "TWELVE_DATA_FNO_API_KEY", "TD_FNO_API_KEY":
				if c.TwelveDataFnoKey == "" {
					c.TwelveDataFnoKey = v
				}
			}
		}
	}
}

func getEnv(key, def string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return def
}
