package predictor

import (
	"fmt"
	"log"
	"strings"
	"time"
)

// Backtester 回测引擎
type Backtester struct {
	db       *Database
	strategy Strategy
}

// NewBacktester 创建回测引擎
func NewBacktester(db *Database, strategy Strategy) *Backtester {
	return &Backtester{
		db:       db,
		strategy: strategy,
	}
}

// BacktestConfig 回测配置
type BacktestConfig struct {
	StartTime            time.Time
	EndTime              time.Time
	IntervalMinutes      int
	CheckpointMinutes    []int // 检查点的分钟偏移（如 [3, 5, 8] 表示区间开始后3分钟、5分钟、8分钟）
	UseLiveAPI           bool  // 是否使用实时 API（而非数据库数据）
}

// BacktestReport 回测报告
type BacktestReport struct {
	StartTime          time.Time
	EndTime            time.Time
	TotalIntervals     int
	TotalPredictions   int
	CorrectPredictions int
	Accuracy           float64
	UpAccuracy         float64
	DownAccuracy       float64
	Predictions        []PredictionResult
}

// PredictionResult 单个预测结果
type PredictionResult struct {
	IntervalStart   time.Time
	IntervalEnd     time.Time
	StartPrice      float64
	EndPrice        float64
	PredictedUp     float64
	PredictedDown   float64
	ActualResult    string
	PredictedResult string
	IsCorrect       bool
	Reason          string
}

// Run 执行回测
func (b *Backtester) Run(config BacktestConfig) (*BacktestReport, error) {
	log.Printf("开始回测: %s 至 %s", config.StartTime.Format("2006-01-02 15:04"), config.EndTime.Format("2006-01-02 15:04"))
	log.Printf("检查点配置: 区间开始后 %v 分钟", config.CheckpointMinutes)

	var predictions []PredictionResult
	currentTime := config.StartTime

	for currentTime.Before(config.EndTime) {
		intervalStart := GetIntervalStart(currentTime, config.IntervalMinutes)
		intervalEnd := intervalStart.Add(time.Duration(config.IntervalMinutes) * time.Minute)

		// 如果区间结束时间超过回测结束时间，停止
		if intervalEnd.After(config.EndTime) {
			break
		}

		log.Printf("处理区间: %s - %s", intervalStart.Format("15:04"), intervalEnd.Format("15:04"))

		// 处理该区间的所有检查点
		results, err := b.processIntervalWithCheckpoints(intervalStart, intervalEnd, config)
		if err != nil {
			log.Printf("警告: 处理区间失败: %v", err)
			currentTime = intervalEnd
			continue
		}

		predictions = append(predictions, results...)

		// 移动到下一个区间
		currentTime = intervalEnd
	}

	// 生成报告
	report := b.generateReport(config.StartTime, config.EndTime, predictions)

	// 保存回测结果到数据库
	if err := b.saveBacktestResult(report); err != nil {
		log.Printf("警告: 保存回测结果失败: %v", err)
	}

	return report, nil
}

// processIntervalWithCheckpoints 处理单个区间的多个检查点
func (b *Backtester) processIntervalWithCheckpoints(intervalStart, intervalEnd time.Time, config BacktestConfig) ([]PredictionResult, error) {
	// 获取历史数据（区间开始前60分钟）
	historyStart := intervalStart.Add(-60 * time.Minute)
	var priceHistory []PricePoint
	var err error

	if config.UseLiveAPI {
		// 使用实时 API 获取数据
		priceHistory, err = FetchBTCPriceHistory(60)
		if err != nil {
			return nil, fmt.Errorf("获取价格历史失败: %w", err)
		}
	} else {
		// 从数据库获取历史数据
		priceHistory, err = b.db.GetPriceDataRange(historyStart, intervalEnd)
		if err != nil {
			return nil, fmt.Errorf("获取数据库价格数据失败: %w", err)
		}

		if len(priceHistory) == 0 {
			return nil, fmt.Errorf("区间 %s 没有足够的历史数据", intervalStart.Format("2006-01-02 15:04"))
		}
	}

	// 找到起点价格和终点价格
	startPrice := FindPriceAtTime(priceHistory, intervalStart)
	endPrice := FindPriceAtTime(priceHistory, intervalEnd)

	if startPrice == 0 || endPrice == 0 {
		return nil, fmt.Errorf("无法找到起点或终点价格")
	}

	// 判断实际结果
	actualResult := "down"
	if endPrice >= startPrice {
		actualResult = "up"
	}

	// 计算检查点时间
	checkpointTimes := b.calculateCheckpointTimes(intervalStart, intervalEnd, config.CheckpointMinutes)

	var results []PredictionResult

	// 在每个检查点进行预测
	for checkpointIndex, checkpointTime := range checkpointTimes {
		// 找到检查点时刻的价格
		currentPrice := FindPriceAtTime(priceHistory, checkpointTime)
		if currentPrice == 0 {
			log.Printf("警告: 检查点 %d (%s) 没有找到价格数据，跳过", checkpointIndex, checkpointTime.Format("15:04:05"))
			continue
		}

		// 获取检查点时刻的恐慌指数（从数据库读取历史数据）
		fearGreed, fearGreedClass, err := b.db.GetFearGreedIndexAt(checkpointTime)
		if err != nil {
			log.Printf("警告: 无法获取恐慌指数，使用默认值 (50, Neutral): %v", err)
			fearGreed = 50
			fearGreedClass = "Neutral"
		}

		// 计算技术指标（使用检查点之前的历史数据）
		checkpointHistory := filterPriceDataBefore(priceHistory, checkpointTime)
		indicators := CalculateIndicators(checkpointHistory)

		// 构建策略输入
		input := StrategyInput{
			IntervalStart:  intervalStart,
			IntervalEnd:    intervalEnd,
			StartPrice:     startPrice,
			CurrentTime:    checkpointTime,
			CurrentPrice:   currentPrice,
			PriceHistory:   checkpointHistory,
			Indicators:     indicators,
			FearGreed:      fearGreed,
			FearGreedClass: fearGreedClass,
		}

		// 执行策略预测
		prediction, err := b.strategy.Predict(input)
		if err != nil {
			log.Printf("警告: 检查点 %d 策略预测失败: %v", checkpointIndex, err)
			continue
		}

		// 判断预测结果
		predictedResult := "down"
		predictedProb := prediction.DownProbability * 100
		if prediction.UpProbability > prediction.DownProbability {
			predictedResult = "up"
			predictedProb = prediction.UpProbability * 100
		}
		isCorrect := actualResult == predictedResult

		// 保存预测到数据库
		pred := Prediction{
			IntervalStart:     intervalStart,
			IntervalEnd:       intervalEnd,
			StartPrice:        startPrice,
			PredictionTime:    checkpointTime,
			CheckpointIndex:   checkpointIndex,
			CurrentPrice:      currentPrice,
			FearGreed:         fearGreed,
			FearGreedClass:    fearGreedClass,
			PredictedUpProb:   prediction.UpProbability,
			PredictedDownProb: prediction.DownProbability,
			Reason:            prediction.Reason,
			ActualEndPrice:    endPrice,
			ActualResult:      actualResult,
			IsCorrect:         isCorrect,
		}

		if _, err := b.db.SavePrediction(pred); err != nil {
			log.Printf("警告: 保存预测记录失败: %v", err)
		}

		// 添加到结果列表
		results = append(results, PredictionResult{
			IntervalStart:   intervalStart,
			IntervalEnd:     intervalEnd,
			StartPrice:      startPrice,
			EndPrice:        endPrice,
			PredictedUp:     prediction.UpProbability,
			PredictedDown:   prediction.DownProbability,
			ActualResult:    actualResult,
			PredictedResult: predictedResult,
			IsCorrect:       isCorrect,
			Reason:          fmt.Sprintf("[检查点%d @ %s, 价格$%.2f, 恐慌%d] %s", checkpointIndex, checkpointTime.Format("15:04"), currentPrice, fearGreed, prediction.Reason),
		})

		log.Printf("  检查点 %d/%d @ %s: 价格 $%.2f, 恐慌指数 %d (%s), 预测 %s (%.0f%%), 实际 %s %s",
			checkpointIndex+1, len(checkpointTimes),
			checkpointTime.Format("15:04"),
			currentPrice, fearGreed, fearGreedClass,
			predictedResult, predictedProb,
			actualResult,
			map[bool]string{true: "✓", false: "✗"}[isCorrect],
		)
	}

	return results, nil
}

// calculateCheckpointTimes 计算检查点时间
func (b *Backtester) calculateCheckpointTimes(intervalStart, intervalEnd time.Time, checkpointMinutes []int) []time.Time {
	if len(checkpointMinutes) == 0 {
		// 默认只在区间开始时检查
		return []time.Time{intervalStart}
	}

	var times []time.Time
	intervalDuration := intervalEnd.Sub(intervalStart)

	// 根据指定的分钟偏移创建检查点
	for _, minutes := range checkpointMinutes {
		// 计算检查点时间
		checkpointTime := intervalStart.Add(time.Duration(minutes) * time.Minute)

		// 确保检查点在区间内
		if checkpointTime.Before(intervalEnd) && !checkpointTime.Before(intervalStart) {
			times = append(times, checkpointTime)
		} else {
			log.Printf("警告: 检查点 %d 分钟超出区间范围（区间长度 %.0f 分钟），跳过",
				minutes, intervalDuration.Minutes())
		}
	}

	// 如果所有检查点都超出范围，至少返回区间开始时间
	if len(times) == 0 {
		log.Printf("警告: 所有检查点都超出范围，使用区间开始时间")
		times = append(times, intervalStart)
	}

	return times
}

// filterPriceDataBefore 过滤检查点之前的价格数据
func filterPriceDataBefore(priceHistory []PricePoint, beforeTime time.Time) []PricePoint {
	var filtered []PricePoint
	for _, p := range priceHistory {
		if p.Timestamp.Before(beforeTime) || p.Timestamp.Equal(beforeTime) {
			filtered = append(filtered, p)
		}
	}
	return filtered
}

// processInterval 处理单个时间区间（旧版本，保留以兼容）
func (b *Backtester) processInterval(intervalStart, intervalEnd time.Time, useLiveAPI bool) (*PredictionResult, error) {
	// 获取历史数据（区间开始前60分钟）
	historyStart := intervalStart.Add(-60 * time.Minute)
	var priceHistory []PricePoint
	var err error

	if useLiveAPI {
		// 使用实时 API 获取数据（注意：这会很慢，因为要等待真实时间）
		priceHistory, err = FetchBTCPriceHistory(60)
		if err != nil {
			return nil, fmt.Errorf("获取价格历史失败: %w", err)
		}
	} else {
		// 从数据库获取历史数据
		priceHistory, err = b.db.GetPriceDataRange(historyStart, intervalEnd)
		if err != nil {
			return nil, fmt.Errorf("获取数据库价格数据失败: %w", err)
		}

		if len(priceHistory) == 0 {
			return nil, fmt.Errorf("区间 %s 没有足够的历史数据", intervalStart.Format("2006-01-02 15:04"))
		}
	}

	// 找到起点价格和终点价格
	startPrice := FindPriceAtTime(priceHistory, intervalStart)
	endPrice := FindPriceAtTime(priceHistory, intervalEnd)

	if startPrice == 0 || endPrice == 0 {
		return nil, fmt.Errorf("无法找到起点或终点价格")
	}

	// 计算技术指标
	indicators := CalculateIndicators(priceHistory)

	// 获取恐慌贪婪指数（回测时使用默认值）
	fearGreed := 50
	fearGreedClass := "Neutral"

	// 构建策略输入
	input := StrategyInput{
		IntervalStart:  intervalStart,
		IntervalEnd:    intervalEnd,
		StartPrice:     startPrice,
		CurrentTime:    intervalStart, // 回测时假设在区间开始时预测
		CurrentPrice:   startPrice,
		PriceHistory:   priceHistory,
		Indicators:     indicators,
		FearGreed:      fearGreed,
		FearGreedClass: fearGreedClass,
	}

	// 执行策略预测
	prediction, err := b.strategy.Predict(input)
	if err != nil {
		return nil, fmt.Errorf("策略预测失败: %w", err)
	}

	// 判断实际结果
	actualResult := "down"
	if endPrice >= startPrice {
		actualResult = "up"
	}

	// 判断预测结果
	predictedResult := "down"
	if prediction.UpProbability > prediction.DownProbability {
		predictedResult = "up"
	}

	isCorrect := actualResult == predictedResult

	// 保存预测到数据库
	pred := Prediction{
		IntervalStart:     intervalStart,
		IntervalEnd:       intervalEnd,
		StartPrice:        startPrice,
		PredictionTime:    intervalStart,
		PredictedUpProb:   prediction.UpProbability,
		PredictedDownProb: prediction.DownProbability,
		Reason:            prediction.Reason,
		ActualEndPrice:    endPrice,
		ActualResult:      actualResult,
		IsCorrect:         isCorrect,
	}

	if _, err := b.db.SavePrediction(pred); err != nil {
		log.Printf("警告: 保存预测记录失败: %v", err)
	}

	return &PredictionResult{
		IntervalStart:   intervalStart,
		IntervalEnd:     intervalEnd,
		StartPrice:      startPrice,
		EndPrice:        endPrice,
		PredictedUp:     prediction.UpProbability,
		PredictedDown:   prediction.DownProbability,
		ActualResult:    actualResult,
		PredictedResult: predictedResult,
		IsCorrect:       isCorrect,
		Reason:          prediction.Reason,
	}, nil
}

// generateReport 生成回测报告
func (b *Backtester) generateReport(startTime, endTime time.Time, predictions []PredictionResult) *BacktestReport {
	totalPredictions := len(predictions)
	correctPredictions := 0
	upCorrect := 0
	upTotal := 0
	downCorrect := 0
	downTotal := 0

	for _, pred := range predictions {
		if pred.IsCorrect {
			correctPredictions++
		}

		if pred.ActualResult == "up" {
			upTotal++
			if pred.IsCorrect {
				upCorrect++
			}
		} else {
			downTotal++
			if pred.IsCorrect {
				downCorrect++
			}
		}
	}

	accuracy := 0.0
	if totalPredictions > 0 {
		accuracy = float64(correctPredictions) / float64(totalPredictions)
	}

	upAccuracy := 0.0
	if upTotal > 0 {
		upAccuracy = float64(upCorrect) / float64(upTotal)
	}

	downAccuracy := 0.0
	if downTotal > 0 {
		downAccuracy = float64(downCorrect) / float64(downTotal)
	}

	return &BacktestReport{
		StartTime:          startTime,
		EndTime:            endTime,
		TotalPredictions:   totalPredictions,
		CorrectPredictions: correctPredictions,
		Accuracy:           accuracy,
		UpAccuracy:         upAccuracy,
		DownAccuracy:       downAccuracy,
		Predictions:        predictions,
	}
}

// saveBacktestResult 保存回测结果
func (b *Backtester) saveBacktestResult(report *BacktestReport) error {
	result := BacktestResult{
		StartTime:          report.StartTime,
		EndTime:            report.EndTime,
		TotalPredictions:   report.TotalPredictions,
		CorrectPredictions: report.CorrectPredictions,
		Accuracy:           report.Accuracy,
		TotalReturn:        0, // TODO: 计算收益
	}

	return b.db.SaveBacktestResult(result)
}

// PrintReport 打印回测报告
func PrintBacktestReport(report *BacktestReport) {
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("回测报告")
	fmt.Println(strings.Repeat("=", 60))
	fmt.Printf("回测时间段: %s 至 %s\n",
		report.StartTime.Format("2006-01-02 15:04"),
		report.EndTime.Format("2006-01-02 15:04"))
	fmt.Printf("总预测次数: %d\n", report.TotalPredictions)
	fmt.Printf("正确预测次数: %d\n", report.CorrectPredictions)
	fmt.Printf("总体准确率: %.2f%%\n", report.Accuracy*100)
	fmt.Printf("上涨预测准确率: %.2f%%\n", report.UpAccuracy*100)
	fmt.Printf("下跌预测准确率: %.2f%%\n", report.DownAccuracy*100)
	fmt.Println(strings.Repeat("=", 60))

	// 打印详细预测结果（最多显示最近10条）
	fmt.Println("\n最近预测结果 (最多显示10条):")
	fmt.Println(strings.Repeat("-", 60))
	displayCount := 10
	if len(report.Predictions) < displayCount {
		displayCount = len(report.Predictions)
	}

	startIdx := len(report.Predictions) - displayCount
	for i := startIdx; i < len(report.Predictions); i++ {
		pred := report.Predictions[i]
		correctMark := "✗"
		if pred.IsCorrect {
			correctMark = "✓"
		}

		fmt.Printf("[%s] %s | 起: $%.2f → 终: $%.2f | 预测: %s (%.0f%%) | 实际: %s | %s\n",
			correctMark,
			pred.IntervalStart.Format("15:04"),
			pred.StartPrice,
			pred.EndPrice,
			pred.PredictedResult,
			pred.PredictedUp*100,
			pred.ActualResult,
			shortenReason(pred.Reason, 40),
		)
	}
	fmt.Println(strings.Repeat("=", 60) + "\n")
}

// shortenReason 缩短原因文本
func shortenReason(reason string, maxLen int) string {
	if len(reason) <= maxLen {
		return reason
	}
	return reason[:maxLen-3] + "..."
}
