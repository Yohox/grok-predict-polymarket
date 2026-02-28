package predictor

import (
	"math"
)

// TechnicalIndicators 技术指标集合
type TechnicalIndicators struct {
	SMA5 float64 // 5分钟简单移动平均
	RSI  float64 // 相对强弱指数
	MACD float64 // MACD 值
	ATR  float64 // 平均真实波幅
}

// CalculateSMA 计算简单移动平均
func CalculateSMA(prices []float64, period int) float64 {
	if len(prices) < period {
		period = len(prices)
	}

	sum := 0.0
	for i := len(prices) - period; i < len(prices); i++ {
		sum += prices[i]
	}

	return sum / float64(period)
}

// CalculateRSI 计算相对强弱指数 (RSI)
func CalculateRSI(prices []float64, period int) float64 {
	if len(prices) < period+1 {
		return 50.0 // 默认中性值
	}

	gains := 0.0
	losses := 0.0

	// 计算价格变化
	for i := len(prices) - period; i < len(prices); i++ {
		change := prices[i] - prices[i-1]
		if change > 0 {
			gains += change
		} else {
			losses += -change
		}
	}

	avgGain := gains / float64(period)
	avgLoss := losses / float64(period)

	if avgLoss == 0 {
		return 100.0
	}

	rs := avgGain / avgLoss
	rsi := 100 - (100 / (1 + rs))

	return rsi
}

// CalculateEMA 计算指数移动平均
func CalculateEMA(prices []float64, period int) float64 {
	if len(prices) == 0 {
		return 0
	}

	if len(prices) < period {
		return CalculateSMA(prices, len(prices))
	}

	multiplier := 2.0 / (float64(period) + 1.0)
	ema := CalculateSMA(prices[:period], period)

	for i := period; i < len(prices); i++ {
		ema = (prices[i]-ema)*multiplier + ema
	}

	return ema
}

// CalculateMACD 计算 MACD (Moving Average Convergence Divergence)
func CalculateMACD(prices []float64) float64 {
	if len(prices) < 26 {
		return 0.0
	}

	ema12 := CalculateEMA(prices, 12)
	ema26 := CalculateEMA(prices, 26)

	macd := ema12 - ema26
	return macd
}

// CalculateATR 计算平均真实波幅 (Average True Range)
func CalculateATR(highs, lows, closes []float64, period int) float64 {
	if len(highs) < period+1 || len(lows) < period+1 || len(closes) < period+1 {
		return 0.0
	}

	trueRanges := make([]float64, 0)

	for i := 1; i < len(closes); i++ {
		highLow := highs[i] - lows[i]
		highClose := math.Abs(highs[i] - closes[i-1])
		lowClose := math.Abs(lows[i] - closes[i-1])

		tr := math.Max(highLow, math.Max(highClose, lowClose))
		trueRanges = append(trueRanges, tr)
	}

	// 计算平均
	if len(trueRanges) < period {
		period = len(trueRanges)
	}

	sum := 0.0
	for i := len(trueRanges) - period; i < len(trueRanges); i++ {
		sum += trueRanges[i]
	}

	return sum / float64(period)
}

// CalculateIndicators 计算所有技术指标
func CalculateIndicators(pricePoints []PricePoint) TechnicalIndicators {
	prices := make([]float64, len(pricePoints))
	highs := make([]float64, len(pricePoints))
	lows := make([]float64, len(pricePoints))

	for i, p := range pricePoints {
		prices[i] = p.Price
		highs[i] = p.High
		lows[i] = p.Low
	}

	return TechnicalIndicators{
		SMA5: CalculateSMA(prices, 5),
		RSI:  CalculateRSI(prices, 14),
		MACD: CalculateMACD(prices),
		ATR:  CalculateATR(highs, lows, prices, 14),
	}
}
