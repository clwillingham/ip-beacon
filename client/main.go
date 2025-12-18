package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/clwillingham/ip-beacon/shared/crypto"
	"github.com/clwillingham/ip-beacon/shared/models"
)

const (
	defaultConfigDir  = ".ip-beacon"
	defaultKeyFile    = "keys.json"
	defaultConfigFile = "config.json"
)

type Config struct {
	ServerURL  string `json:"server_url"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Token      string `json:"token,omitempty"`
	Interval   int    `json:"interval_minutes"`
}

type Client struct {
	config  *Config
	keyPair *crypto.KeyPair
}

func main() {
	init := flag.Bool("init", false, "Initialize client and generate keys")
	configPath := flag.String("config", "", "Path to config directory (default: ~/.ip-beacon)")
	flag.Parse()

	if *configPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatalf("Failed to get home directory: %v", err)
		}
		*configPath = filepath.Join(home, defaultConfigDir)
	}

	if *init {
		if err := initializeClient(*configPath); err != nil {
			log.Fatalf("Failed to initialize client: %v", err)
		}
		return
	}

	client, err := loadClient(*configPath)
	if err != nil {
		log.Fatalf("Failed to load client: %v", err)
	}

	log.Printf("IP Beacon Client started")
	log.Printf("Device: %s (%s)", client.config.DeviceName, client.config.DeviceID)
	log.Printf("Server: %s", client.config.ServerURL)
	log.Printf("Reporting interval: %d minutes", client.config.Interval)

	// Attempt self-registration
	if err := client.registerDevice(); err != nil {
		log.Printf("Registration failed or pending: %v", err)
		log.Printf("Waiting for admin approval...")
	}

	// Initial report
	if err := client.reportIP(); err != nil {
		log.Printf("Failed to report IP: %v", err)
	}

	// Setup reporting loop
	ticker := time.NewTicker(time.Duration(client.config.Interval) * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		if err := client.reportIP(); err != nil {
			log.Printf("Failed to report IP: %v", err)
		}
	}
}

func initializeClient(configPath string) error {
	// Create config directory
	if err := os.MkdirAll(configPath, 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Generate keys
	keyPair, err := crypto.GenerateKeyPair()
	if err != nil {
		return fmt.Errorf("failed to generate keys: %w", err)
	}

	keyFile := filepath.Join(configPath, defaultKeyFile)
	if err := crypto.SaveKeyPair(keyPair, keyFile); err != nil {
		return fmt.Errorf("failed to save keys: %w", err)
	}

	// Create config
	config := &Config{
		ServerURL:  "http://localhost:8080",
		DeviceID:   generateDeviceID(),
		DeviceName: getHostname(),
		Interval:   5,
	}

	configFile := filepath.Join(configPath, defaultConfigFile)
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(configFile, data, 0600); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	fmt.Println("✓ Client initialized successfully!")
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Printf("1. Edit config: %s\n", configFile)
	fmt.Println("   - Update server_url to your server's address")
	fmt.Println("   - Add \"token\" field if you have a registration token (enables auto-approval)")
	fmt.Println("   - Optionally change device_name")
	fmt.Println()
	fmt.Printf("2. Option A - With Token (Auto-approval):\n")
	fmt.Println("   - Add token to config.json")
	fmt.Println("   - Start client, it will auto-register and be approved")
	fmt.Println()
	fmt.Printf("2. Option B - Manual Approval:\n")
	fmt.Println("   - Start client without token")
	fmt.Println("   - Admin approves from web interface")
	fmt.Println()
	fmt.Printf("3. Start the client:\n")
	fmt.Printf("   ip-beacon-client\n")
	fmt.Println()
	fmt.Println("Your device info (for manual registration if needed):")
	fmt.Printf("   Device ID: %s\n", config.DeviceID)
	fmt.Printf("   Device Name: %s\n", config.DeviceName)
	fmt.Printf("   Public Key: %s\n", crypto.PublicKeyToString(keyPair.PublicKey))
	fmt.Println()

	return nil
}

func loadClient(configPath string) (*Client, error) {
	// Load config
	configFile := filepath.Join(configPath, defaultConfigFile)
	configData, err := os.ReadFile(configFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read config (run with -init to initialize): %w", err)
	}

	var config Config
	if err := json.Unmarshal(configData, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	// Load keys
	keyFile := filepath.Join(configPath, defaultKeyFile)
	keyPair, err := crypto.LoadKeyPair(keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load keys: %w", err)
	}

	return &Client{
		config:  &config,
		keyPair: keyPair,
	}, nil
}

func (c *Client) registerDevice() error {
	regRequest := models.RegistrationRequest{
		DeviceID:  c.config.DeviceID,
		PublicKey: crypto.PublicKeyToString(c.keyPair.PublicKey),
		Name:      c.config.DeviceName,
		Token:     c.config.Token,
	}

	data, err := json.Marshal(regRequest)
	if err != nil {
		return fmt.Errorf("failed to marshal registration request: %w", err)
	}

	url := c.config.ServerURL + "/api/register"
	resp, err := http.Post(url, "application/json", bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("failed to send registration: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	
	if resp.StatusCode == http.StatusOK {
		var result map[string]interface{}
		if err := json.Unmarshal(body, &result); err == nil {
			status, _ := result["device_status"].(string)
			if status == "approved" {
				log.Printf("✓ Device registered and approved")
				return nil
			} else if status == "pending" {
				return fmt.Errorf("registration pending admin approval")
			}
		}
		log.Printf("✓ Device registered")
		return nil
	}

	return fmt.Errorf("server returned error: %s - %s", resp.Status, string(body))
}

func (c *Client) reportIP() error {
	// Get current public IP
	ip, err := c.getPublicIP()
	if err != nil {
		return fmt.Errorf("failed to get public IP: %w", err)
	}

	// Create report
	timestamp := time.Now()
	message := []byte(fmt.Sprintf("%s:%s:%d", c.config.DeviceID, ip, timestamp.Unix()))
	signature := crypto.Sign(message, c.keyPair.PrivateKey)

	report := models.IPReport{
		DeviceID:  c.config.DeviceID,
		IP:        ip,
		Timestamp: timestamp,
		Signature: signature,
	}

	// Send report
	data, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("failed to marshal report: %w", err)
	}

	url := c.config.ServerURL + "/api/report"
	resp, err := http.Post(url, "application/json", bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("failed to send report: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server returned error: %s - %s", resp.Status, string(body))
	}

	log.Printf("IP reported successfully: %s", ip)
	return nil
}

func (c *Client) getPublicIP() (string, error) {
	// Try multiple services for reliability
	services := []string{
		"https://api.ipify.org",
		"https://icanhazip.com",
		"https://ifconfig.me/ip",
	}

	for _, service := range services {
		resp, err := http.Get(service)
		if err != nil {
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				continue
			}
			ip := string(bytes.TrimSpace(body))
			if ip != "" {
				return ip, nil
			}
		}
	}

	return "", fmt.Errorf("failed to get public IP from any service")
}

func generateDeviceID() string {
	return fmt.Sprintf("device-%d", time.Now().Unix())
}

func getHostname() string {
	hostname, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return hostname
}
