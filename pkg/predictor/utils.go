package predictor

import (
	"encoding/json"
	"os"
	"strings"
	"time"
)

// LoadEnv 加载 .env 文件
func LoadEnv() error {
	data, err := os.ReadFile(".env")
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			os.Setenv(key, value)
		}
	}

	return nil
}

// GetIntervalStart 获取区间起点时间（整除 interval 的时间点）
func GetIntervalStart(t time.Time, intervalMinutes int) time.Time {
	minutes := t.Minute()
	remainder := minutes % intervalMinutes
	return t.Add(-time.Duration(remainder) * time.Minute).Truncate(time.Minute)
}

// FindPriceAtTime 查找指定时间的价格
func FindPriceAtTime(priceHistory []PricePoint, targetTime time.Time) float64 {
	var closestPrice float64
	minDiff := time.Hour * 24

	for _, p := range priceHistory {
		diff := p.Timestamp.Sub(targetTime)
		if diff < 0 {
			diff = -diff
		}
		if diff < minDiff {
			minDiff = diff
			closestPrice = p.Price
		}
	}

	return closestPrice
}

const (
	IntervalMinutes = 15
	Spread          = 0.05
)

// Config 配置结构
type Config struct {
	GrokAPIKey          string  `json:"grok_api_key"`
	GrokAPIURL          string  `json:"grok_api_url"`
	Spread              float64 `json:"spread"`
	Timezone            string  `json:"timezone"`
	IntervalMinutes     int     `json:"interval_minutes"`
	BacktestCheckpoints []int   `json:"backtest_checkpoints"` // 检查点的分钟偏移（如 [3, 5, 8]）
	BinanceAPIURL       string  `json:"binance_api_url"`
	FearGreedAPIURL     string  `json:"fear_greed_api_url"`
	PolymarketEnabled   bool    `json:"polymarket_enabled"`
}

// LoadConfig 加载配置文件
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	// 设置默认值
	if len(config.BacktestCheckpoints) == 0 {
		config.BacktestCheckpoints = []int{0} // 默认只在区间开始时检查
	}

	return &config, nil
}
