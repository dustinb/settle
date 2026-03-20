package lib

import (
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Settings struct {
	Skip                   bool    `yaml:"skip"`
	TempLow                float64 `yaml:"tempLow"`
	TempHigh               float64 `yaml:"tempHigh"`
	TempCutoff             float64 `yaml:"tempCutoff"`
	MaxPower               float64 `yaml:"maxPower"`
	VRTempHigh             int     `yaml:"vrTempHigh"`
	ExpectedHashRateFactor float64 `yaml:"expectedHashRateFactor"`
	ErrorTarget            float64 `yaml:"errorTarget"`
	FrequencyStep          int     `yaml:"frequencyStep"`
	VoltageStep            int     `yaml:"voltageStep"`
	TuningSamples          int     `yaml:"tuningSamples"`
	AdjustmentSamples      int     `yaml:"adjustmentSamples"`
	MetricsInterval        int     `yaml:"metricsInterval"`
	StationID              string  `yaml:"stationID"`

	MetricsTime time.Duration
}

type SettingsFile struct {
	Defaults  Settings            `yaml:"defaults"`
	Overrides map[string]Settings `yaml:"overrides"`
}

// GetSettings returns the settings for the given hostname
func GetSettings(hostname string) Settings {
	settingsFile := SettingsFile{}
	yamlFile, err := os.Open("settings.yaml")
	if err != nil {
		panic(err)
	}
	defer yamlFile.Close()
	yaml.NewDecoder(yamlFile).Decode(&settingsFile)

	defaultSettings := settingsFile.Defaults

	defaultSettings.MetricsTime = time.Duration(defaultSettings.MetricsInterval) * time.Second

	if hostname == "" {
		return defaultSettings
	}

	// Check for overrides and merge any overrides with the default settings
	overrideSettings, ok := settingsFile.Overrides[hostname]
	if ok {
		if overrideSettings.Skip {
			defaultSettings.Skip = true
		}
		if overrideSettings.TempLow != 0 {
			defaultSettings.TempLow = overrideSettings.TempLow
		}
		if overrideSettings.TempHigh != 0 {
			defaultSettings.TempHigh = overrideSettings.TempHigh
		}
		if overrideSettings.TempCutoff != 0 {
			defaultSettings.TempCutoff = overrideSettings.TempCutoff
		}
		if overrideSettings.MaxPower != 0 {
			defaultSettings.MaxPower = overrideSettings.MaxPower
		}
	}
	return defaultSettings
}
