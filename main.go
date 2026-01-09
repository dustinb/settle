package main

import (
	"fmt"
	"log"
	"os"
	"sort"
	"sync"
	"time"

	"oldbute.com/settle/lib"
)

const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
)

func main() {
	// Initialize the database
	lib.InitDB()

	// Load default settings
	settings := lib.GetSettings("")
	log.Printf("Settings: %v", settings)

	// Start the weather collection
	go lib.StartWeatherPoll()

	// read multiple hostnames from the command line args
	hostnames := make(map[string]bool)
	for _, arg := range os.Args[1:] {
		hostnames[arg] = true
	}
	if len(hostnames) == 0 {
		hostnames["all"] = true
	}

	// Scan the network for Bitaxe IPs
	ips := lib.ScanNetwork(hostnames)

	// Update metrics every x seconds
	metricsPoll := time.NewTicker(settings.MetricsTime)

	// Periodic network scan for any Bitaxe IP changes
	networkPoll := time.NewTicker(10 * time.Minute)

	log.Printf("Metrics interval: %s", settings.MetricsTime)
	log.Printf("Tuning interval: %s", time.Duration(settings.TuningSamples)*settings.MetricsTime)
	log.Printf("Adjustment interval: %s\n", time.Duration(settings.AdjustmentSamples)*settings.MetricsTime)

	var waitgroup sync.WaitGroup

	for {
		select {
		case <-networkPoll.C:
			// Scan the network for Bitaxe IPs
			ips = lib.ScanNetwork(hostnames)
		case <-metricsPoll.C:
			totalHashRate := 0.0

			fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", "Hostname", "Freq", "Voltage", "Settle",
				"Temp", "VRTemp", "HRate", "Watts", "Error", "Efficiency")

			screenOutput := make([]string, len(ips))

			for index, ip := range ips {
				waitgroup.Add(1)
				go func(ip string) {
					defer waitgroup.Done()
					info := lib.GetSystemInfo(ip)
					if info.Hostname == "" {
						return
					}
					totalHashRate += info.HashRate

					// Start up invalid values
					if info.Temp < 0 || info.HashRate < 0 {
						return
					}

					// Let Bitaxe start up for a minute
					if info.UpTimeSeconds < 60 {
						return
					}

					config := lib.UpdateMetrics(ip, info)

					hostSettings := lib.GetSettings(info.Hostname)

					screenOutput[index] = fmt.Sprintf("%s\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\t%.2f\n",
						info.Hostname, info.Frequency, info.CoreVoltage,
						formatTuning(config, hostSettings),
						formatTemp(info, hostSettings),
						formatVRTemp(info, hostSettings),
						formatHashRate(config, info, hostSettings),
						formatPower(info, hostSettings),
						formatErrorRate(config, hostSettings),
						info.Power/(info.HashRate/1000),
					)

					// This Bitaxe is in tuning mode either T1 or T2
					if config.Tuning > 0 && config.Samples%hostSettings.TuningSamples == 0 {
						if config.Tuning == 1 {
							efficiency(config, info) // T1 - Efficiency tuning
							return
						}
						errorCorrection(config, info) // T2 - Error correction
						return
					}

					// Threshold cutoffs every time we poll metrics
					if info.Temp > settings.TempCutoff || info.Power > settings.MaxPower+1 || int(info.VRTemp) > settings.VRTempHigh {
						adjust(config, info)
						return
					}

					// Maybe adjust frequency
					if config.Samples%hostSettings.AdjustmentSamples == 0 {
						adjust(config, info)
					}
				}(ip)
			}
			waitgroup.Wait()

			// Sort the screenOutput slice before printing.
			sort.Strings(screenOutput)
			for _, line := range screenOutput {
				if line != "" {
					fmt.Print(line)
				}
			}
			fmt.Print("\n")

			if totalHashRate >= 1000.0 {
				fmt.Printf("Total: %.2f Th/s", totalHashRate/1000.0)
			} else {
				fmt.Printf("Total: %.2f Gh/s", totalHashRate)
			}

			fmt.Printf("\tOutside: %.2f°F", lib.WeatherData.OutsideTemp)
			fmt.Printf("\tGarage: %.2f°F %.2f%% humidity", lib.WeatherData.Temp, lib.WeatherData.Humidity)
			fmt.Print("\n\n")
		}
	}
}

// keeping adjustment simple for now, we either step up or down frequency to target temperature
func adjust(config lib.Config, info lib.Info) {
	settings := lib.GetSettings(config.Hostname)
	if info.Temp > settings.TempHigh || info.Power > settings.MaxPower+1 || info.VRTemp >= float64(settings.VRTempHigh) {
		// Create a new config with step down frequency
		newConfig := lib.Config{
			Sequence:       config.Sequence + 1,
			Tuning:         1,
			Hostname:       config.Hostname,
			MacAddr:        config.MacAddr,
			IP:             config.IP,
			Frequency:      config.Frequency - settings.FrequencyStep,
			FrequencySteps: config.FrequencySteps - 1,
			CoreVoltage:    config.CoreVoltage,
		}
		newConfig.Save()
		lib.PatchAxe(newConfig.Frequency, newConfig.CoreVoltage, newConfig.IP)
	}

	// No frequency step up if we're at limits
	if info.Power > settings.MaxPower-1 && info.Power < settings.MaxPower+1 {
		return
	}

	if info.VRTemp >= float64(settings.VRTempHigh)*0.95 {
		return
	}

	if info.Temp > settings.TempLow {
		return
	}

	// Step up frequency
	newConfig := lib.Config{
		Sequence:       config.Sequence + 1,
		Frequency:      config.Frequency + settings.FrequencyStep,
		FrequencySteps: config.FrequencySteps + 1,
		CoreVoltage:    config.CoreVoltage,
		Tuning:         1,
		Hostname:       config.Hostname,
		MacAddr:        config.MacAddr,
		IP:             config.IP,
	}
	newConfig.Save()
	lib.PatchAxe(newConfig.Frequency, newConfig.CoreVoltage, newConfig.IP)
}

// Step down voltage until error reate is high or hash rate is low
func efficiency(config lib.Config, info lib.Info) {
	settings := lib.GetSettings(config.Hostname)
	if config.AvgErrorRate >= settings.ErrorTarget || config.AvgHashRate < info.ExpectedHashRate*settings.ExpectedHashRateFactor {
		config.Tuning = 2
		config.Save()
		return
	}
	config.CoreVoltage = config.CoreVoltage - settings.VoltageStep
	config.CoreVoltageSteps = config.CoreVoltageSteps - 1
	config.ResetStats()
	config.Save()

	lib.PatchAxe(config.Frequency, config.CoreVoltage, config.IP)
}

func errorCorrection(config lib.Config, info lib.Info) {
	settings := lib.GetSettings(config.Hostname)
	if config.AvgErrorRate <= settings.ErrorTarget && config.AvgHashRate >= info.ExpectedHashRate*settings.ExpectedHashRateFactor {
		config.Tuning = 0
		config.Save()
		return
	}

	config.CoreVoltage = config.CoreVoltage + settings.VoltageStep
	config.CoreVoltageSteps = config.CoreVoltageSteps + 1
	config.ResetStats()
	config.Save()

	lib.PatchAxe(config.Frequency, config.CoreVoltage, config.IP)
}

// formatTemp will color the temperature
func formatTemp(info lib.Info, settings lib.Settings) string {
	if info.Temp > settings.TempCutoff {
		return colorRed + fmt.Sprintf("%.0f", info.Temp) + colorReset
	}
	if info.Temp > settings.TempHigh {
		return colorYellow + fmt.Sprintf("%.0f", info.Temp) + colorReset
	}
	return colorGreen + fmt.Sprintf("%.0f", info.Temp) + colorReset
}

// formatVRTemp will color the voltage regulator temperature
func formatVRTemp(info lib.Info, settings lib.Settings) string {
	if int(info.VRTemp) > settings.VRTempHigh {
		return colorRed + fmt.Sprintf("%.0f", info.VRTemp) + colorReset
	}
	return colorGreen + fmt.Sprintf("%.0f", info.VRTemp) + colorReset
}

// formatHashRate will color the hash rate
func formatHashRate(config lib.Config, info lib.Info, settings lib.Settings) string {
	if config.AvgHashRate >= info.ExpectedHashRate*settings.ExpectedHashRateFactor {
		return colorGreen + fmt.Sprintf("%.0f", config.AvgHashRate) + colorReset
	}
	return colorRed + fmt.Sprintf("%.0f", config.AvgHashRate) + colorReset
}

func formatPower(info lib.Info, settings lib.Settings) string {

	if info.Power > settings.MaxPower+1 {
		return colorRed + fmt.Sprintf("%.0f", info.Power) + colorReset
	}

	if info.Power > settings.MaxPower {
		return colorYellow + fmt.Sprintf("%.0f", info.Power) + colorReset
	}

	return colorGreen + fmt.Sprintf("%.0f", info.Power) + colorReset
}

func formatErrorRate(config lib.Config, settings lib.Settings) string {
	if config.AvgErrorRate <= settings.ErrorTarget {
		return colorGreen + fmt.Sprintf("%.2f", config.AvgErrorRate) + colorReset
	}
	if config.AvgErrorRate > .10 {
		return colorRed + fmt.Sprintf("%.2f", config.AvgErrorRate) + colorReset
	}
	return colorYellow + fmt.Sprintf("%.2f", config.AvgErrorRate) + colorReset
}

func formatTuning(config lib.Config, settings lib.Settings) string {
	if config.Tuning == 0 {
		// Run time based on samples and metrics interval
		dur := time.Duration(config.Samples) * settings.MetricsTime
		return formatDuration(dur)
	}
	if config.Tuning == 1 {
		return "T1"
	}
	return "T2"
}

func formatDuration(dur time.Duration) string {
	seconds := int(dur.Seconds())

	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}

	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}

	hours := minutes / 60
	if hours < 24 {
		return fmt.Sprintf("%dh", hours)
	}

	days := hours / 24
	return fmt.Sprintf("%dd", days)
}
