package main

import (
	"fmt"
	"log"
	"time"

	"awesomeProject14/pkg/predictor"
)

func main() {
	// 加载环境变量
	if err := predictor.LoadEnv(); err != nil {
		log.Printf("Warning: Could not load .env file: %v", err)
	}

	// 初始化数据库
	db, err := predictor.NewDatabase("btc_predictor.db")
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	defer db.Close()

	fmt.Println("=== BTC 15分钟涨跌预测系统 ===")
	fmt.Println()

	// 1. 确定时间窗口
	now := time.Now()
	intervalStart := predictor.GetIntervalStart(now, predictor.IntervalMinutes)
	intervalEnd := intervalStart.Add(predictor.IntervalMinutes * time.Minute)

	fmt.Printf("当前时间: %s\n", now.Format("2006-01-02 15:04:05 MST"))
	fmt.Printf("区间起点: %s\n", intervalStart.Format("2006-01-02 15:04:05 MST"))
	fmt.Printf("区间终点: %s\n", intervalEnd.Format("2006-01-02 15:04:05 MST"))
	fmt.Printf("剩余时间: %.1f 分钟\n\n", time.Until(intervalEnd).Minutes())

	// 2. 获取 BTC 价格数据
	fmt.Println("正在获取 BTC 价格数据...")
	priceHistory, err := predictor.FetchBTCPriceHistory(60)
	if err != nil {
		log.Fatalf("获取价格历史失败: %v", err)
	}

	// 保存价格数据到数据库
	if err := db.SavePriceData(priceHistory); err != nil {
		log.Printf("警告: 保存价格数据失败: %v", err)
	}

	currentPrice, err := predictor.GetCurrentBTCPrice()
	if err != nil {
		log.Fatalf("获取当前价格失败: %v", err)
	}

	// 找到区间起点的价格
	startPrice := predictor.FindPriceAtTime(priceHistory, intervalStart)
	if startPrice == 0 {
		startPrice = priceHistory[0].Price
	}

	fmt.Printf("区间起点价格: $%.2f\n", startPrice)
	fmt.Printf("当前价格: $%.2f\n", currentPrice)
	fmt.Printf("价格变化: $%.2f (%.3f%%)\n\n", currentPrice-startPrice, (currentPrice-startPrice)/startPrice*100)

	// 3. 计算技术指标
	fmt.Println("正在计算技术指标...")
	indicators := predictor.CalculateIndicators(priceHistory)
	fmt.Printf("5分钟 SMA: $%.2f\n", indicators.SMA5)
	fmt.Printf("RSI (14): %.2f\n", indicators.RSI)
	fmt.Printf("MACD: %.2f\n", indicators.MACD)
	fmt.Printf("ATR (14): $%.2f\n\n", indicators.ATR)

	// 4. 获取恐慌与贪婪指数
	fmt.Println("正在获取恐慌与贪婪指数...")
	fearGreedValue, fearGreedClass, err := predictor.GetFearGreedIndex()
	if err != nil {
		log.Printf("警告: 获取恐慌与贪婪指数失败: %v", err)
		fearGreedValue = 50
		fearGreedClass = "Neutral"
	}
	fmt.Printf("恐慌与贪婪指数: %d (%s)\n\n", fearGreedValue, fearGreedClass)

	// 5. 执行策略预测
	fmt.Println("正在调用 Grok API 进行预测...")
	strategy := predictor.NewGrokStrategy(predictor.Spread)
	input := predictor.StrategyInput{
		IntervalStart:  intervalStart,
		IntervalEnd:    intervalEnd,
		StartPrice:     startPrice,
		CurrentTime:    now,
		CurrentPrice:   currentPrice,
		PriceHistory:   priceHistory,
		Indicators:     indicators,
		FearGreed:      fearGreedValue,
		FearGreedClass: fearGreedClass,
	}

	prediction, err := strategy.Predict(input)
	if err != nil {
		log.Fatalf("预测失败: %v", err)
	}

	// 6. 保存预测到数据库
	pred := predictor.Prediction{
		IntervalStart:     intervalStart,
		IntervalEnd:       intervalEnd,
		StartPrice:        startPrice,
		PredictionTime:    now,
		PredictedUpProb:   prediction.UpProbability,
		PredictedDownProb: prediction.DownProbability,
		Reason:            prediction.Reason,
	}
	predID, err := db.SavePrediction(pred)
	if err != nil {
		log.Printf("警告: 保存预测记录失败: %v", err)
	} else {
		fmt.Printf("预测记录已保存 (ID: %d)\n", predID)
	}

	// 7. 输出结果
	fmt.Println("\n=== 预测结果 ===")
	fmt.Printf("上涨概率: %.1f%%\n", prediction.UpProbability*100)
	fmt.Printf("下跌概率: %.1f%%\n", prediction.DownProbability*100)
	fmt.Printf("分析原因: %s\n", prediction.Reason)
	fmt.Println("\n=== 预测完成 ===")
}
