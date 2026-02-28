package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"awesomeProject14/pkg/predictor"
)

func main() {
	// 定义命令行参数
	dbPath := flag.String("db", "btc_predictor.db", "数据库文件路径")
	configPath := flag.String("config", "config.json", "配置文件路径")
	startTime := flag.String("start", "", "回测开始时间 (格式: 2006-01-02 15:04)")
	endTime := flag.String("end", "", "回测结束时间 (格式: 2006-01-02 15:04)")
	flag.Parse()

	// 加载环境变量
	if err := predictor.LoadEnv(); err != nil {
		log.Printf("Warning: Could not load .env file: %v", err)
	}

	// 加载配置文件
	config, err := predictor.LoadConfig(*configPath)
	if err != nil {
		log.Printf("Warning: Could not load config file: %v, using defaults", err)
		config = &predictor.Config{
			BacktestCheckpoints: []int{0}, // 默认只在区间开始时检查
			IntervalMinutes:     15,
			Spread:              0.05,
		}
	}

	// 初始化数据库
	db, err := predictor.NewDatabase(*dbPath)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	defer db.Close()

	fmt.Println("=== 回测模式 ===")

	if *startTime == "" || *endTime == "" {
		log.Fatalf("回测模式需要指定开始和结束时间。使用 -start 和 -end 参数")
	}

	start, err := time.ParseInLocation("2006-01-02 15:04", *startTime, time.Local)
	if err != nil {
		log.Fatalf("解析开始时间失败: %v", err)
	}

	end, err := time.ParseInLocation("2006-01-02 15:04", *endTime, time.Local)
	if err != nil {
		log.Fatalf("解析结束时间失败: %v", err)
	}

	// 创建策略和回测引擎
	strategy := predictor.NewGrokStrategy(config.Spread)
	backtester := predictor.NewBacktester(db, strategy)

	// 执行回测
	backtestConfig := predictor.BacktestConfig{
		StartTime:         start,
		EndTime:           end,
		IntervalMinutes:   config.IntervalMinutes,
		CheckpointMinutes: config.BacktestCheckpoints,
		UseLiveAPI:        false, // 使用数据库数据
	}

	report, err := backtester.Run(backtestConfig)
	if err != nil {
		log.Fatalf("回测失败: %v", err)
	}

	// 打印报告
	predictor.PrintBacktestReport(report)
}
