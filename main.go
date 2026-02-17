package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go-ocr/ocr"
)

type Config struct {
	AnthropicAPIKey string `json:"anthropic_api_key"`
	InputPath       string `json:"input_path"`
	OutputDir       string `json:"output_dir"`
}

func loadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("error reading config file: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("error parsing config file: %w", err)
	}
	return cfg, nil
}

func main() {
	cfg, err := loadConfig("config.json")
	if err != nil {
		fmt.Println(err)
		return
	}

	fileBytes, err := os.ReadFile(cfg.InputPath)
	if err != nil {
		fmt.Println("Error reading input file:", err)
		return
	}

	fmt.Println("Processing with Claude Haiku 4.5...")
	result, err := ocr.ExtractInvoice(context.Background(), cfg.AnthropicAPIKey, fileBytes, cfg.InputPath)

	// Save raw response if we got one (even on parse error)
	if result != nil {
		if err := os.MkdirAll(cfg.OutputDir, 0755); err != nil {
			fmt.Println("Error creating output directory:", err)
			return
		}

		rawPath := filepath.Join(cfg.OutputDir, "raw_response.txt")
		os.WriteFile(rawPath, []byte(result.RawResponse), 0644)

		fmt.Printf("Model: %s | Input tokens: %d | Output tokens: %d\n",
			result.Model, result.InputTokens, result.OutputTokens)
	}

	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	jsonData, err := json.MarshalIndent(result.Invoice, "", "  ")
	if err != nil {
		fmt.Println(err)
		return
	}

	baseName := strings.TrimSuffix(filepath.Base(cfg.InputPath), filepath.Ext(cfg.InputPath))
	outputPath := filepath.Join(cfg.OutputDir, baseName+".json")
	if err := os.WriteFile(outputPath, jsonData, 0644); err != nil {
		fmt.Println("Error writing file:", err)
		return
	}
	fmt.Println("Saved to", outputPath)
	fmt.Println(string(jsonData))
}
