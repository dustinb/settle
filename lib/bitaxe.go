package lib

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Info struct {
	ASICModel         string  `json:"ASICModel"`
	AutoFanSpeed      int     `json:"autoFanSpeed"`
	AsicCount         int     `json:"asicCount"`
	BestDifficulty    string  `json:"bestDifficulty"`
	BoardVersion      string  `json:"boardVersion"`
	CoreVoltage       int     `json:"coreVoltage"`
	CoreVoltageActual int     `json:"coreVoltageActual"`
	Current           float64 `json:"current"`
	ErrorPercentage   float64 `json:"errorPercentage"`
	FanRPM            int     `json:"fanrpm"`
	FanSpeed          float64 `json:"fanspeed"`
	FreeHeap          int     `json:"freeHeap"`
	Frequency         int     `json:"frequency"`
	HashRate          float64 `json:"hashRate"`
	ExpectedHashRate  float64 `json:"expectedHashRate"`
	Hostname          string  `json:"hostname"`
	MacAddr           string  `json:"macAddr"`
	OverHeatMode      int     `json:"overheat_mode"`
	Power             float64 `json:"power"`
	SharesAccepted    int     `json:"sharesAccepted"`
	SharesRejected    int     `json:"sharesRejected"`
	SmallCoreCount    int     `json:"smallCoreCount"`
	StratumDifficulty int     `json:"stratumDifficulty"`
	Temp              float64 `json:"temp"`
	UpTimeSeconds     int     `json:"uptimeSeconds"`
	Voltage           float64 `json:"voltage"`
	VRTemp            float64 `json:"vrTemp"`
}

const DHCP_START = 1
const DHCP_END = 254

// Create a single shared HTTP client for all requests
var httpClient = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:       100,
		IdleConnTimeout:    90 * time.Second,
		DisableCompression: true,
		DisableKeepAlives:  false, // Enable keep-alives
	},
}

// GetSystemInfo gets the system info from the Bitaxe
func GetSystemInfo(ip string) Info {
	resp, err := httpClient.Get("http://" + ip + "/api/system/info")
	if err != nil {
		return Info{}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Info{}
	}

	info := Info{}
	if err := json.Unmarshal(body, &info); err != nil {
		return Info{}
	}
	return info
}

// patchAxe will update the Bitaxe configuration with new frequency and core voltage.  We also reset the stats
// for this configuration.
func PatchAxe(frequency int, coreVoltage int, ip string) {

	type info struct {
		Frequency   int `json:"frequency"`
		CoreVoltage int `json:"coreVoltage"`
	}

	patch := info{
		Frequency:   frequency,
		CoreVoltage: coreVoltage,
	}

	json, _ := json.Marshal(patch)
	req, _ := http.NewRequest("PATCH", "http://"+ip+"/api/system", bytes.NewBuffer(json))
	_, err := httpClient.Do(req)
	if err != nil {
		log.Printf("Error patching Bitaxe: %s", err)
	}
}

// ScanNetwork scans the network for the Bitaxe returning all the IPs found
func ScanNetwork(hostnames map[string]bool) []string {
	var ips []string
	var mutex sync.Mutex
	var waitgroup sync.WaitGroup

	log.Printf("Scanning network for Bitaxes...")
	addrs, _ := net.InterfaceAddrs()
	for _, address := range addrs {
		host, _ := address.(*net.IPNet)
		if host.IP.IsLoopback() {
			continue
		}
		// Check for IPv4
		if host.IP.To4() == nil {
			continue
		}
		log.Print(host.IP.String())
		octets := strings.Split(host.IP.String(), ".")
		network := octets[0] + "." + octets[1] + "." + octets[2] + ".%d"

		for i := DHCP_START; i < DHCP_END+1; i++ {
			ip := fmt.Sprintf(network, i)
			waitgroup.Add(1)
			go func() {
				defer waitgroup.Done()
				info := GetSystemInfo(ip)
				if info.Hostname == "" {
					return
				}
				settings := GetSettings(info.Hostname)
				log.Printf("Hostname: %s", info.Hostname)
				log.Printf("Settings: %v", settings)
				if settings.Skip {
					log.Printf("Skipping Bitaxe: %s", info.Hostname)
					return
				}
				_, scanAll := hostnames["all"]
				_, scanHostname := hostnames[info.Hostname]
				if !scanAll && !scanHostname {
					return
				}
				if info.Hostname != "" {
					log.Printf("Found Bitaxe: %s %s", ip, info.Hostname)
					mutex.Lock()

					// Don't add the same IP twice
					for _, i := range ips {
						if i == ip {
							mutex.Unlock()
							return
						}
					}

					ips = append(ips, ip)
					mutex.Unlock()
				}
			}()
		}
	}
	waitgroup.Wait()
	return ips
}
