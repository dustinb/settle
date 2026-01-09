#include <AHT20.h>
#include <Wire.h>
#include <WiFi.h>
#include <WebServer.h>  // For ESP32. For ESP8266, use: #include <ESP8266WebServer.h>
#include "wifi_credentials.h"

AHT20 aht20;
WebServer server(80);  // For ESP8266, use: ESP8266WebServer server(80);

// Global variables to store sensor readings
float currentTemp = 0.0;
float currentHumidity = 0.0;

void setup() {
  Serial.begin(115200);
  Wire.begin();
  
  // Wait for serial to initialize
  while (!Serial) {
    delay(100);
  }
  
  // Connect to WiFi
  Serial.println();
  Serial.print("Connecting to WiFi network: ");
  Serial.println(ssid);
  
  WiFi.mode(WIFI_STA);
  WiFi.begin(ssid, password);
  
  while (WiFi.status() != WL_CONNECTED) {
    delay(500);
    Serial.print(".");
  }
  
  Serial.println();
  Serial.println("WiFi connected!");
  Serial.print("IP address: ");
  Serial.println(WiFi.localIP());
  Serial.print("Subnet mask: ");
  Serial.println(WiFi.subnetMask());
  Serial.print("Gateway: ");
  Serial.println(WiFi.gatewayIP());
  
  if (!aht20.begin()) {
    Serial.println("AHT20 sensor not found!");
  } else {
    Serial.println("AHT20 sensor initialized successfully");
  }
  
  // Set up web server routes
  server.on("/temp", handleTemp);
  
  // Start the server
  server.begin();
  Serial.println("HTTP server started");
  Serial.print("Access the API at: http://");
  Serial.print(WiFi.localIP());
  Serial.println("/temp");
}

void handleTemp() {
  // Return JSON response with current temperature and humidity
  String json = "{";
  json += "\"temp\": ";
  json += String(currentTemp, 2);
  json += ", \"humidity\": ";
  json += String(currentHumidity, 2);
  json += "}";
  
  server.send(200, "application/json", json);
}

void loop() {
  // Handle client requests
  server.handleClient();
  
  // Read sensor values and store in global variables
  currentTemp = aht20.getTemperature();
  currentHumidity = aht20.getHumidity();

  Serial.print("Temp: ");
  Serial.println(currentTemp);
  Serial.print("Humidity: ");
  Serial.println(currentHumidity);
  
  delay(1500);
}
