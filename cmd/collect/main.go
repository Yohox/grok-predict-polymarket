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
	startTime := flag.String("start", "", "开始时间 (格式: 2006-01-02 15:04)")
	endTime := flag.String("end", "", "结束时间 (格式: 2006-01-02 15:04)")
	flag.Parse()

	// 加载环境变量
	if err := predictor.LoadEnv(); err != nil {
		log.Printf("Warning: Could not load .env file: %v", err)
	}

	// 初始化数据库
	db, err := predictor.NewDatabase(*dbPath)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	defer db.Close()

	fmt.Println("=== 数据采集模式 ===")

	var start, end time.Time

	if *startTime == "" {
		// 默认采集最近 24 小时的数据
		end = time.Now()
		start = end.Add(-24 * time.Hour)
	} else {
		start, err = time.Parse("2006-01-02 15:04", *startTime)
		if err != nil {
			log.Fatalf("解析开始时间失败: %v", err)
		}

		if *endTime == "" {
			end = time.Now()
		} else {
			end, err = time.Parse("2006-01-02 15:04", *endTime)
			if err != nil {
				log.Fatalf("解析结束时间失败: %v", err)
			}
		}
	}

	collector := predictor.NewDataCollector(db)
	if err := collector.CollectHistoricalData(start, end); err != nil {
		log.Fatalf("数据采集失败: %v", err)
	}

	fmt.Println("\n数据采集完成！")
}
