package lib

import (
	"encoding/json"
	"net/http"
	"time"
)

type Weather struct {
	Properties Properties `json:"properties"`
}

type Properties struct {
	Timestamp   time.Time   `json:"timestamp"`
	Temperature Temperature `json:"temperature"`
}

type Temperature struct {
	Value float64 `json:"value"`
}

type GarageTemp struct {
	Temp     float64 `json:"temp"`
	Humidity float64 `json:"humidity"`
}

type TempRecord struct {
	Temp        float64 `json:"temp"`
	Humidity    float64 `json:"humidity"`
	OutsideTemp float64 `json:"outsideTemp"`
}

var WeatherData TempRecord

func StartWeatherPoll() {

	garageTemp := getGarageTemp()
	WeatherData = TempRecord{
		Temp:        garageTemp.Temp*9/5 + 32,
		Humidity:    garageTemp.Humidity,
		OutsideTemp: getAmbientTemperature()*9/5 + 32,
	}

	weatherPoll := time.NewTicker(5 * time.Minute)
	defer weatherPoll.Stop()
	for range weatherPoll.C {
		garageTemp := getGarageTemp()
		WeatherData.Temp = garageTemp.Temp*9/5 + 32
		WeatherData.Humidity = garageTemp.Humidity
		WeatherData.OutsideTemp = getAmbientTemperature()*9/5 + 32
	}
}

func getAmbientTemperature() float64 {
	settings := GetSettings("")
	url := "https://api.weather.gov/stations/" + settings.StationID + "/observations/latest"
	resp, err := http.Get(url)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()

	var data Weather
	err = json.NewDecoder(resp.Body).Decode(&data)
	if err != nil {
		return 0
	}

	return data.Properties.Temperature.Value
}

func getGarageTemp() GarageTemp {
	notFound := GarageTemp{
		Temp:     0.0,
		Humidity: 0.0,
	}
	url := "http://192.168.1.152/temp"
	resp, err := http.Get(url)
	if err != nil {
		return notFound
	}
	defer resp.Body.Close()

	var data GarageTemp
	err = json.NewDecoder(resp.Body).Decode(&data)
	if err != nil {
		return notFound
	}

	return data
}
