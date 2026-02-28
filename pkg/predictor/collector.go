package predictor

import (
	"fmt"
	"log"
	"strconv"
	"time"
)

// DataCollector 数据采集器
type DataCollector struct {
	db *Database
}

// NewDataCollector 创建数据采集器
func NewDataCollector(db *Database) *DataCollector {
	return &DataCollector{db: db}
}

// CollectHistoricalData 采集历史数据
func (c *DataCollector) CollectHistoricalData(startTime, endTime time.Time) error {
	log.Printf("开始采集历史数据: %s 至 %s",
		startTime.Format("2006-01-02 15:04"),
		endTime.Format("2006-01-02 15:04"))

	// 计算总共需要多少分钟的数据
	duration := endTime.Sub(startTime)
	totalMinutes := int(duration.Minutes())

	// Binance API 一次最多返回 1000 条数据
	// 我们分批获取，每次获取 1000 条（约 16.7 小时）
	batchSize := 1000
	collected := 0

	currentEnd := endTime
	for currentEnd.After(startTime) {
		currentStart := currentEnd.Add(-time.Duration(batchSize) * time.Minute)
		if currentStart.Before(startTime) {
			currentStart = startTime
			// 调整实际获取的数量
			actualMinutes := int(currentEnd.Sub(currentStart).Minutes())
			if actualMinutes < batchSize {
				batchSize = actualMinutes
			}
		}

		log.Printf("正在获取 %s 至 %s 的数据 (%d 分钟)...",
			currentStart.Format("2006-01-02 15:04"),
			currentEnd.Format("2006-01-02 15:04"),
			batchSize)

		// 调用 Binance API 获取指定时间范围的数据
		data, err := FetchBTCPriceHistoryRange(currentStart, currentEnd)
		if err != nil {
			log.Printf("警告: 获取数据失败: %v，继续下一批次", err)
			currentEnd = currentStart
			time.Sleep(200 * time.Millisecond)
			continue
		}

		if len(data) == 0 {
			log.Printf("警告: 未获取到数据，跳过该批次")
			currentEnd = currentStart
			time.Sleep(200 * time.Millisecond)
			continue
		}

		// 保存到数据库
		if err := c.db.SavePriceData(data); err != nil {
			return fmt.Errorf("保存价格数据失败: %w", err)
		}

		collected += len(data)
		progress := float64(collected) / float64(totalMinutes) * 100
		if progress > 100 {
			progress = 100
		}
		log.Printf("已采集 %d 条数据，进度约 %.1f%%", collected, progress)

		// 移动时间窗口
		currentEnd = currentStart

		// 避免触发 API 限流，稍微延迟
		time.Sleep(200 * time.Millisecond)
	}

	log.Printf("数据采集完成！共采集 %d 条数据", collected)

	// 采集恐慌与贪婪指数
	log.Printf("正在采集恐慌与贪婪指数...")
	if err := c.collectFearGreedIndex(startTime, endTime); err != nil {
		log.Printf("警告: 恐慌与贪婪指数采集失败: %v", err)
	}

	return nil
}

// collectFearGreedIndex 采集历史恐慌与贪婪指数
func (c *DataCollector) collectFearGreedIndex(startTime, endTime time.Time) error {
	// 计算需要多少天的数据
	duration := endTime.Sub(startTime)
	days := int(duration.Hours() / 24)
	if days < 1 {
		days = 1
	}
	if days > 365 {
		days = 365 // API 最大支持 365 天
	}

	// 获取历史数据
	history, err := GetFearGreedHistory(days + 1) // 多获取一天以确保覆盖
	if err != nil {
		return fmt.Errorf("获取恐慌与贪婪指数失败: %w", err)
	}

	saved := 0
	for _, record := range history {
		// 解析时间戳
		timestampInt, err := strconv.ParseInt(record.Timestamp, 10, 64)
		if err != nil {
			log.Printf("警告: 无法解析时间戳 %s: %v", record.Timestamp, err)
			continue
		}
		timestamp := time.Unix(timestampInt, 0)

		// 只保存在指定时间范围内的数据
		if timestamp.Before(startTime) || timestamp.After(endTime) {
			continue
		}

		// 解析值
		value := 0
		fmt.Sscanf(record.Value, "%d", &value)

		// 保存到数据库
		if err := c.db.SaveFearGreedIndex(timestamp, value, record.ValueClassification); err != nil {
			log.Printf("警告: 保存恐慌与贪婪指数失败 (时间: %s): %v", timestamp.Format("2006-01-02"), err)
			continue
		}

		saved++
	}

	log.Printf("恐慌与贪婪指数采集完成！共保存 %d 条数据", saved)
	return nil
}

