package predictor

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Strategy 策略接口
type Strategy interface {
	Predict(data StrategyInput) (*PredictionOutput, error)
	Name() string
}

// StrategyInput 策略输入数据
type StrategyInput struct {
	IntervalStart time.Time
	IntervalEnd   time.Time
	StartPrice    float64
	CurrentTime   time.Time
	CurrentPrice  float64
	PriceHistory  []PricePoint
	Indicators    TechnicalIndicators
	FearGreed     int
	FearGreedClass string
}

// PredictionOutput 策略输出
type PredictionOutput struct {
	UpProbability   float64
	DownProbability float64
	Reason          string
}

// GrokStrategy Grok AI 策略
type GrokStrategy struct {
	spread float64
}

// NewGrokStrategy 创建 Grok 策略
func NewGrokStrategy(spread float64) *GrokStrategy {
	return &GrokStrategy{spread: spread}
}

// Name 策略名称
func (s *GrokStrategy) Name() string {
	return "Grok AI Strategy"
}

// Predict 执行预测
func (s *GrokStrategy) Predict(input StrategyInput) (*PredictionOutput, error) {
	prompt := s.buildPrompt(input)

	response, err := CallGrokAPI(prompt)
	if err != nil {
		return nil, fmt.Errorf("failed to call Grok API: %w", err)
	}

	// 解析 JSON 响应
	output, err := s.parseResponse(response)
	if err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return output, nil
}

// buildPrompt 构建 Prompt
func (s *GrokStrategy) buildPrompt(input StrategyInput) string {
	// 构建历史价格数据字符串
	priceDataStr := ""
	for _, p := range input.PriceHistory {
		priceDataStr += fmt.Sprintf("  - %s: $%.2f\n", p.Timestamp.Format("15:04"), p.Price)
	}

	prompt := fmt.Sprintf(`You are a quantitative trading AI specializing in short-term BTC price predictions and Polymarket order strategies. Your task is to:

Predict the probability that BTC price will rise or fall by the end of the 15-minute interval, based on the provided data. Define "rise" (Up) as the price at the end of the interval >= starting price (even by $0.01), matching Polymarket's resolution rules (using Chainlink oracle). "Fall" (Down) is the opposite.

Provided Data:
- Interval start time: %s
- Interval start BTC price: $%.2f USD (from Binance at start)
- Current time: %s
- Current BTC price: $%.2f USD (real-time from Binance)
- Interval end time: %s
- Historical BTC price data (last 60 minutes, 1-minute K-line from Binance):
%s
- Technical indicators (recent analysis):
  - 5-min SMA: $%.2f (simple moving average of last 5 minutes closes)
  - RSI (14-period): %.2f (neutral; >70 overbought, <30 oversold)
  - MACD: %.2f (positive value indicates bullish momentum)
  - ATR (14-period, approx): $%.2f (measures volatility; higher means more price swing)
- Market sentiment: Fear & Greed Index %d (%s), Recent news: No major news.

Step-by-Step Reasoning:
1. Analyze time remaining: From current time to end time, estimate momentum needed for Up/Down.
2. Compare current price to start price: Current delta is %.3f%%, volatility (ATR) suggests possible swing.
3. Analyze historical data: Identify trend (up/down/sideways), momentum from last 10min.
4. Evaluate indicators: Bullish signals (e.g., RSI >50, positive MACD, SMA rising) increase Up prob; bearish decrease.
5. Incorporate sentiment: High greed favors Up; fear favors Down.
6. Predict probabilities: Up Prob XX%%, Down Prob (100%% - Up Prob).

Output Format:
- Output only in JSON format with exactly three fields:
{
"up_probability": "XX%%",
"down_probability": "XX%%",
"reason": "brief explanation including key factors and risks"
}`,
		input.IntervalStart.Format("2006-01-02 15:04 MST"),
		input.StartPrice,
		input.CurrentTime.Format("2006-01-02 15:04 MST"),
		input.CurrentPrice,
		input.IntervalEnd.Format("2006-01-02 15:04 MST"),
		priceDataStr,
		input.Indicators.SMA5,
		input.Indicators.RSI,
		input.Indicators.MACD,
		input.Indicators.ATR,
		input.FearGreed,
		input.FearGreedClass,
		(input.CurrentPrice-input.StartPrice)/input.StartPrice*100,
	)

	return prompt
}

// parseResponse 解析 Grok 响应
func (s *GrokStrategy) parseResponse(response string) (*PredictionOutput, error) {
	// 尝试找到 JSON 部分
	start := strings.Index(response, "{")
	end := strings.LastIndex(response, "}")

	if start == -1 || end == -1 {
		return nil, fmt.Errorf("no JSON found in response")
	}

	jsonStr := response[start : end+1]

	var result struct {
		UpProbability   string `json:"up_probability"`
		DownProbability string `json:"down_probability"`
		Reason          string `json:"reason"`
	}

	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON: %w", err)
	}

	// 解析百分比
	upProb := parsePercentage(result.UpProbability)
	downProb := parsePercentage(result.DownProbability)

	return &PredictionOutput{
		UpProbability:   upProb,
		DownProbability: downProb,
		Reason:          result.Reason,
	}, nil
}

// parsePercentage 解析百分比字符串 "58%" -> 0.58
func parsePercentage(s string) float64 {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "%")

	var val float64
	fmt.Sscanf(s, "%f", &val)

	// 如果是 0-100 范围，转换为 0-1
	if val > 1.0 {
		val = val / 100.0
	}

	return val
}
