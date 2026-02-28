package predictor

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// PricePoint 价格数据点
type PricePoint struct {
	Timestamp time.Time
	Price     float64
	High      float64
	Low       float64
}

// BinanceKline Binance K线数据
// [开盘时间, 开盘价, 最高价, 最低价, 收盘价, 成交量, 收盘时间, ...]
type BinanceKline []interface{}

// BinanceTickerPrice Binance 当前价格
type BinanceTickerPrice struct {
	Symbol string `json:"symbol"`
	Price  string `json:"price"`
}

// FetchBTCPriceHistory 获取 BTC 历史价格数据（最近 N 分钟）
func FetchBTCPriceHistory(minutes int) ([]PricePoint, error) {
	// 使用 Binance API 获取 K线数据
	// interval=1m 表示1分钟K线，limit 表示获取多少条数据
	url := fmt.Sprintf("https://api.binance.com/api/v3/klines?symbol=BTCUSDT&interval=1m&limit=%d", minutes)

	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch price data from Binance: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var klines []BinanceKline
	if err := json.Unmarshal(body, &klines); err != nil {
		return nil, fmt.Errorf("failed to parse Binance response: %w", err)
	}

	if len(klines) == 0 {
		return nil, fmt.Errorf("no price data available from Binance")
	}

	return parseBinanceKlines(klines)
}

// FetchBTCPriceHistoryRange 获取指定时间范围的 BTC 价格数据
func FetchBTCPriceHistoryRange(startTime, endTime time.Time) ([]PricePoint, error) {
	// Binance API 支持使用 startTime 和 endTime 参数
	// 时间需要转换为毫秒时间戳
	startMs := startTime.UnixMilli()
	endMs := endTime.UnixMilli()

	// Binance 限制每次最多返回 1000 条数据
	limit := 1000

	url := fmt.Sprintf("https://api.binance.com/api/v3/klines?symbol=BTCUSDT&interval=1m&startTime=%d&endTime=%d&limit=%d",
		startMs, endMs, limit)

	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch price data from Binance: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var klines []BinanceKline
	if err := json.Unmarshal(body, &klines); err != nil {
		return nil, fmt.Errorf("failed to parse Binance response: %w", err)
	}

	if len(klines) == 0 {
		return nil, fmt.Errorf("no price data available from Binance for the specified time range")
	}

	return parseBinanceKlines(klines)
}

// parseBinanceKlines 解析 Binance K线数据
func parseBinanceKlines(klines []BinanceKline) ([]PricePoint, error) {
	// 转换为 PricePoint
	var pricePoints []PricePoint
	for _, kline := range klines {
		// Binance K线格式: [开盘时间, 开盘价, 最高价, 最低价, 收盘价, ...]
		timestamp := time.Unix(int64(kline[0].(float64))/1000, 0)

		closePrice, err := strconv.ParseFloat(kline[4].(string), 64)
		if err != nil {
			continue
		}

		highPrice, err := strconv.ParseFloat(kline[2].(string), 64)
		if err != nil {
			highPrice = closePrice
		}

		lowPrice, err := strconv.ParseFloat(kline[3].(string), 64)
		if err != nil {
			lowPrice = closePrice
		}

		pricePoints = append(pricePoints, PricePoint{
			Timestamp: timestamp,
			Price:     closePrice,
			High:      highPrice,
			Low:       lowPrice,
		})
	}

	if len(pricePoints) == 0 {
		return nil, fmt.Errorf("no valid price data parsed")
	}

	return pricePoints, nil
}

// GetCurrentBTCPrice 获取当前 BTC 价格
func GetCurrentBTCPrice() (float64, error) {
	url := "https://api.binance.com/api/v3/ticker/price?symbol=BTCUSDT"

	resp, err := http.Get(url)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch current price from Binance: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("failed to read response: %w", err)
	}

	var ticker BinanceTickerPrice
	if err := json.Unmarshal(body, &ticker); err != nil {
		return 0, fmt.Errorf("failed to parse Binance price response: %w", err)
	}

	price, err := strconv.ParseFloat(ticker.Price, 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse price value: %w", err)
	}

	return price, nil
}

// FearGreedData 恐慌与贪婪指数数据
type FearGreedData struct {
	Value               string `json:"value"`
	ValueClassification string `json:"value_classification"`
}

// FearGreedResponse API 响应
type FearGreedResponse struct {
	Data []FearGreedData `json:"data"`
}

// GetFearGreedIndex 获取恐慌与贪婪指数
func GetFearGreedIndex() (int, string, error) {
	url := "https://api.alternative.me/fng/"

	resp, err := http.Get(url)
	if err != nil {
		return 0, "", fmt.Errorf("failed to fetch fear & greed index: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, "", fmt.Errorf("failed to read response: %w", err)
	}

	var result FearGreedResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return 0, "", fmt.Errorf("failed to parse response: %w", err)
	}

	if len(result.Data) == 0 {
		return 0, "", fmt.Errorf("no data available")
	}

	value := 0
	fmt.Sscanf(result.Data[0].Value, "%d", &value)

	return value, result.Data[0].ValueClassification, nil
}

// FearGreedHistoricalData 历史恐慌与贪婪指数数据
type FearGreedHistoricalData struct {
	Value               string `json:"value"`
	ValueClassification string `json:"value_classification"`
	Timestamp           string `json:"timestamp"`
	TimeUntilUpdate     string `json:"time_until_update"`
}

// FearGreedHistoricalResponse 历史数据 API 响应
type FearGreedHistoricalResponse struct {
	Name     string                    `json:"name"`
	Data     []FearGreedHistoricalData `json:"data"`
	Metadata struct {
		Error string `json:"error"`
	} `json:"metadata"`
}

// GetFearGreedHistory 获取历史恐慌与贪婪指数（最多365天）
func GetFearGreedHistory(limit int) ([]FearGreedHistoricalData, error) {
	if limit > 365 {
		limit = 365 // API 最大支持 365 天
	}
	if limit < 1 {
		limit = 1
	}

	url := fmt.Sprintf("https://api.alternative.me/fng/?limit=%d", limit)

	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch fear & greed history: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result FearGreedHistoricalResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if len(result.Data) == 0 {
		return nil, fmt.Errorf("no historical data available")
	}

	return result.Data, nil
}
