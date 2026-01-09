package lib

import (
	"log"
	"os"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Config struct {
	Hostname string
	IP       string
	Sequence int `gorm:"primaryKey"`
	Tuning   int // 0 = no tuning, 1 = efficiency, 2 = error correction
	Samples  int // Number of samples for this config

	MacAddr          string `gorm:"primaryKey"`
	Frequency        int
	FrequencySteps   int
	CoreVoltage      int
	CoreVoltageSteps int
	AvgHashRate      float64
	AvgErrorRate     float64
}

var DB *gorm.DB

func InitDB() {
	var err error
	customLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
			Colorful:                  true,
		},
	)
	DB, err = gorm.Open(sqlite.Open("config.db"), &gorm.Config{
		Logger: customLogger,
	})
	if err != nil {
		panic("failed to connect database")
	}
	DB.AutoMigrate(&Config{})
}

// The current config should be the highest sequence for this mac address
func GetConfig(info Info, IP string) Config {
	config := Config{}
	err := DB.Where("mac_addr = ?", info.MacAddr).
		Order("sequence DESC").
		First(&config).Error

	// If record not found, that's expected for new configurations
	if err != nil && err != gorm.ErrRecordNotFound {
		// Only log if it's a different error
		panic(err)
	}

	if config.MacAddr == "" {
		// No config found, create a new one to start with
		config.Sequence = 1
		config.Hostname = info.Hostname
		config.MacAddr = info.MacAddr
		config.IP = IP
		config.Frequency = info.Frequency
		config.CoreVoltage = info.CoreVoltage
	}
	return config
}

// UpdateMetrics updates the metrics for the given IP
func UpdateMetrics(ip string, info Info) Config {
	config := GetConfig(info, ip)

	if config.Frequency != info.Frequency || config.CoreVoltage != info.CoreVoltage {
		// Someone modified frequency or core voltage outside of the tuner. Start over fresh
		DB.Where("mac_addr = ?", info.MacAddr).Delete(&Config{})
		config = Config{}
		config.Sequence = 1
		config.Hostname = info.Hostname
		config.MacAddr = info.MacAddr
	}

	config.IP = ip
	config.Hostname = info.Hostname
	config.Frequency = info.Frequency
	config.CoreVoltage = info.CoreVoltage
	config.Samples = config.Samples + 1
	// Use incremental average formula: new_avg = old_avg + (new_value - old_avg) / n
	config.AvgHashRate = config.AvgHashRate + (info.HashRate-config.AvgHashRate)/float64(config.Samples)
	config.AvgErrorRate = config.AvgErrorRate + (info.ErrorPercentage-config.AvgErrorRate)/float64(config.Samples)

	DB.Save(&config)
	return config
}

func (config *Config) ResetStats() {
	config.AvgHashRate = 0
	config.AvgErrorRate = 0
	config.Samples = 0
}

func (config *Config) Save() {
	DB.Save(config)
}
