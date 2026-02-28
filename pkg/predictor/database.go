package predictor

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Database 数据库连接
type Database struct {
	db *sql.DB
}

// PriceData 价格数据记录
type PriceData struct {
	ID        int64
	Timestamp time.Time
	Price     float64
	High      float64
	Low       float64
	Volume    float64
}

// Prediction 预测记录
type Prediction struct {
	ID                int64
	IntervalStart     time.Time
	IntervalEnd       time.Time
	StartPrice        float64
	PredictionTime    time.Time
	CheckpointIndex   int     // 检查点索引（0表示区间开始，N表示第N个检查点）
	CurrentPrice      float64 // 检查点时刻的价格
	FearGreed         int     // 检查点时刻的恐慌指数
	FearGreedClass    string  // 恐慌指数分类
	PredictedUpProb   float64
	PredictedDownProb float64
	Reason            string
	ActualEndPrice    float64
	ActualResult      string // "up" or "down"
	IsCorrect         bool
}

// BacktestResult 回测结果
type BacktestResult struct {
	ID            int64
	StartTime     time.Time
	EndTime       time.Time
	TotalPredictions int
	CorrectPredictions int
	Accuracy      float64
	TotalReturn   float64
	CreatedAt     time.Time
}

// FearGreedRecord 恐慌与贪婪指数记录
type FearGreedRecord struct {
	ID              int64
	Timestamp       time.Time
	Value           int
	Classification  string
}

// NewDatabase 创建数据库连接
func NewDatabase(dbPath string) (*Database, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	database := &Database{db: db}
	if err := database.initTables(); err != nil {
		return nil, fmt.Errorf("failed to initialize tables: %w", err)
	}

	return database, nil
}

// initTables 初始化数据库表
func (d *Database) initTables() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS price_data (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			timestamp DATETIME NOT NULL,
			price REAL NOT NULL,
			high REAL NOT NULL,
			low REAL NOT NULL,
			volume REAL DEFAULT 0,
			UNIQUE(timestamp)
		)`,
		`CREATE TABLE IF NOT EXISTS predictions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			interval_start DATETIME NOT NULL,
			interval_end DATETIME NOT NULL,
			start_price REAL NOT NULL,
			prediction_time DATETIME NOT NULL,
			checkpoint_index INTEGER DEFAULT 0,
			current_price REAL DEFAULT 0,
			fear_greed INTEGER DEFAULT 50,
			fear_greed_class TEXT DEFAULT 'Neutral',
			predicted_up_prob REAL NOT NULL,
			predicted_down_prob REAL NOT NULL,
			reason TEXT,
			actual_end_price REAL DEFAULT 0,
			actual_result TEXT DEFAULT '',
			is_correct INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS backtest_results (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			start_time DATETIME NOT NULL,
			end_time DATETIME NOT NULL,
			total_predictions INTEGER NOT NULL,
			correct_predictions INTEGER NOT NULL,
			accuracy REAL NOT NULL,
			total_return REAL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS fear_greed_index (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			timestamp DATETIME NOT NULL,
			value INTEGER NOT NULL,
			classification TEXT NOT NULL,
			UNIQUE(timestamp)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_price_timestamp ON price_data(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_prediction_interval ON predictions(interval_start, interval_end)`,
		`CREATE INDEX IF NOT EXISTS idx_fear_greed_timestamp ON fear_greed_index(timestamp)`,
	}

	for _, query := range queries {
		if _, err := d.db.Exec(query); err != nil {
			return fmt.Errorf("failed to execute query: %w", err)
		}
	}

	return nil
}

// SavePriceData 保存价格数据
func (d *Database) SavePriceData(data []PricePoint) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT OR IGNORE INTO price_data (timestamp, price, high, low)
		VALUES (?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, p := range data {
		_, err := stmt.Exec(p.Timestamp, p.Price, p.High, p.Low)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// SavePrediction 保存预测记录
func (d *Database) SavePrediction(pred Prediction) (int64, error) {
	result, err := d.db.Exec(`
		INSERT INTO predictions
		(interval_start, interval_end, start_price, prediction_time,
		 checkpoint_index, current_price, fear_greed, fear_greed_class,
		 predicted_up_prob, predicted_down_prob, reason)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		pred.IntervalStart, pred.IntervalEnd, pred.StartPrice, pred.PredictionTime,
		pred.CheckpointIndex, pred.CurrentPrice, pred.FearGreed, pred.FearGreedClass,
		pred.PredictedUpProb, pred.PredictedDownProb, pred.Reason,
	)
	if err != nil {
		return 0, err
	}

	return result.LastInsertId()
}

// UpdatePredictionResult 更新预测结果
func (d *Database) UpdatePredictionResult(id int64, endPrice float64, result string, isCorrect bool) error {
	_, err := d.db.Exec(`
		UPDATE predictions
		SET actual_end_price = ?, actual_result = ?, is_correct = ?
		WHERE id = ?
	`, endPrice, result, isCorrect, id)
	return err
}

// GetPriceDataRange 获取指定时间范围的价格数据
func (d *Database) GetPriceDataRange(start, end time.Time) ([]PricePoint, error) {
	rows, err := d.db.Query(`
		SELECT timestamp, price, high, low
		FROM price_data
		WHERE timestamp >= ? AND timestamp <= ?
		ORDER BY timestamp ASC
	`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var data []PricePoint
	for rows.Next() {
		var p PricePoint
		if err := rows.Scan(&p.Timestamp, &p.Price, &p.High, &p.Low); err != nil {
			return nil, err
		}
		data = append(data, p)
	}

	return data, rows.Err()
}

// GetPredictions 获取预测记录
func (d *Database) GetPredictions(start, end time.Time) ([]Prediction, error) {
	rows, err := d.db.Query(`
		SELECT id, interval_start, interval_end, start_price, prediction_time,
		       checkpoint_index, current_price, fear_greed, fear_greed_class,
		       predicted_up_prob, predicted_down_prob, reason,
		       actual_end_price, actual_result, is_correct
		FROM predictions
		WHERE interval_start >= ? AND interval_end <= ?
		ORDER BY interval_start ASC, checkpoint_index ASC
	`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var predictions []Prediction
	for rows.Next() {
		var p Prediction
		if err := rows.Scan(
			&p.ID, &p.IntervalStart, &p.IntervalEnd, &p.StartPrice, &p.PredictionTime,
			&p.CheckpointIndex, &p.CurrentPrice, &p.FearGreed, &p.FearGreedClass,
			&p.PredictedUpProb, &p.PredictedDownProb, &p.Reason,
			&p.ActualEndPrice, &p.ActualResult, &p.IsCorrect,
		); err != nil {
			return nil, err
		}
		predictions = append(predictions, p)
	}

	return predictions, rows.Err()
}

// SaveBacktestResult 保存回测结果
func (d *Database) SaveBacktestResult(result BacktestResult) error {
	_, err := d.db.Exec(`
		INSERT INTO backtest_results
		(start_time, end_time, total_predictions, correct_predictions, accuracy, total_return)
		VALUES (?, ?, ?, ?, ?, ?)
	`,
		result.StartTime, result.EndTime, result.TotalPredictions,
		result.CorrectPredictions, result.Accuracy, result.TotalReturn,
	)
	return err
}

// SaveFearGreedIndex 保存恐慌与贪婪指数
func (d *Database) SaveFearGreedIndex(timestamp time.Time, value int, classification string) error {
	_, err := d.db.Exec(`
		INSERT OR REPLACE INTO fear_greed_index (timestamp, value, classification)
		VALUES (?, ?, ?)
	`, timestamp, value, classification)
	return err
}

// GetFearGreedIndexAt 获取指定时间点的恐慌与贪婪指数（取最近的一条记录）
func (d *Database) GetFearGreedIndexAt(timestamp time.Time) (int, string, error) {
	var value int
	var classification string

	err := d.db.QueryRow(`
		SELECT value, classification
		FROM fear_greed_index
		WHERE timestamp <= ?
		ORDER BY timestamp DESC
		LIMIT 1
	`, timestamp).Scan(&value, &classification)

	if err != nil {
		return 0, "", err
	}

	return value, classification, nil
}

// Close 关闭数据库连接
func (d *Database) Close() error {
	return d.db.Close()
}
