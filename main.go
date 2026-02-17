package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/gen2brain/go-fitz"
)

type Item struct {
	Description string `json:"description"`
	Qty         int    `json:"qty"`
	UnitPrice   string `json:"unit_price"`
	GSTRate     string `json:"gst_rate"`
	Subtotal    string `json:"subtotal"`
}

type Invoice struct {
	Seller          string `json:"seller"`
	ABN             string `json:"abn"`
	DocumentDate    string `json:"document_date"`
	OrderNo         string `json:"order_no"`
	OrderDate       string `json:"order_date"`
	BillingAddress  string `json:"billing_address"`
	DeliveryAddress string `json:"delivery_address"`
	Items           []Item `json:"items"`
	ShippingCharges string `json:"shipping_charges"`
	Total           string `json:"total"`
}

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

const prompt = `Extract the invoice data from this image and return ONLY valid JSON (no markdown, no code fences) with this exact structure:
{
  "seller": "company name",
  "abn": "ABN number",
  "document_date": "date",
  "order_no": "order number",
  "order_date": "date",
  "billing_address": "full address",
  "delivery_address": "full address",
  "items": [{"description": "item name", "qty": 1, "unit_price": "price", "gst_rate": "rate", "subtotal": "total"}],
  "shipping_charges": "amount",
  "total": "total amount"
}`

func main() {
	cfg, err := loadConfig("config.json")
	if err != nil {
		fmt.Println(err)
		return
	}

	images, err := loadImages(cfg.InputPath)
	if err != nil {
		fmt.Println("Error loading file:", err)
		return
	}

	// Build content blocks: images first, then the text prompt
	var content []anthropic.ContentBlockParamUnion
	for _, img := range images {
		content = append(content, anthropic.ContentBlockParamUnion{
			OfImage: &anthropic.ImageBlockParam{
				Source: anthropic.ImageBlockParamSourceUnion{
					OfBase64: &anthropic.Base64ImageSourceParam{
						Data:      img,
						MediaType: anthropic.Base64ImageSourceMediaTypeImagePNG,
					},
				},
			},
		})
	}
	content = append(content, anthropic.ContentBlockParamUnion{
		OfText: &anthropic.TextBlockParam{
			Text: prompt,
		},
	})

	client := anthropic.NewClient(
		option.WithAPIKey(cfg.AnthropicAPIKey),
	)

	fmt.Println("Processing with Claude Haiku 4.5...")
	message, err := client.Messages.New(context.Background(), anthropic.MessageNewParams{
		Model:     anthropic.ModelClaudeHaiku4_5,
		MaxTokens: 4096,
		Messages: []anthropic.MessageParam{
			{
				Role:    anthropic.MessageParamRoleUser,
				Content: content,
			},
		},
	})
	if err != nil {
		fmt.Println("Error calling Claude API:", err)
		return
	}

	fmt.Printf("Model: %s | Input tokens: %d | Output tokens: %d\n",
		message.Model, message.Usage.InputTokens, message.Usage.OutputTokens)

	// Extract text from response
	var responseText string
	for _, block := range message.Content {
		if block.Type == "text" {
			responseText = block.Text
		}
	}

	if err := os.MkdirAll(cfg.OutputDir, 0755); err != nil {
		fmt.Println("Error creating output directory:", err)
		return
	}

	// Always save raw response for debugging
	rawPath := filepath.Join(cfg.OutputDir, "raw_response.txt")
	os.WriteFile(rawPath, []byte(responseText), 0644)
	fmt.Println("Raw response saved to", rawPath)

	// Strip markdown code fences if present
	cleaned := extractJSON(responseText)

	// Try to parse as Invoice for clean output
	var invoice Invoice
	if err := json.Unmarshal([]byte(cleaned), &invoice); err != nil {
		fmt.Println("Could not parse as JSON:", err)
		fmt.Println("Check raw response in", rawPath)
		return
	}

	jsonData, err := json.MarshalIndent(invoice, "", "  ")
	if err != nil {
		fmt.Println(err)
		return
	}

	// Derive output filename from input filename
	baseName := strings.TrimSuffix(filepath.Base(cfg.InputPath), filepath.Ext(cfg.InputPath))
	outputPath := filepath.Join(cfg.OutputDir, baseName+".json")
	if err := os.WriteFile(outputPath, jsonData, 0644); err != nil {
		fmt.Println("Error writing file:", err)
		return
	}
	fmt.Println("Saved to", outputPath)
	fmt.Println(string(jsonData))
}

// extractJSON strips markdown code fences and surrounding whitespace to get raw JSON.
func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	// Strip ```json ... ``` or ``` ... ```
	if strings.HasPrefix(s, "```") {
		// Remove opening fence (with optional language tag)
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		// Remove closing fence
		if idx := strings.LastIndex(s, "```"); idx != -1 {
			s = s[:idx]
		}
	}
	return strings.TrimSpace(s)
}

// loadImages reads an image or PDF file and returns base64-encoded images.
// For PDFs, each page is converted to a PNG image.
func loadImages(path string) ([]string, error) {
	ext := strings.ToLower(filepath.Ext(path))

	if ext == ".pdf" {
		return pdfToBase64Images(path)
	}

	// Regular image file
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return []string{base64.StdEncoding.EncodeToString(data)}, nil
}

func pdfToBase64Images(path string) ([]string, error) {
	doc, err := fitz.New(path)
	if err != nil {
		return nil, fmt.Errorf("error opening PDF: %w", err)
	}
	defer doc.Close()

	var images []string
	for i := 0; i < doc.NumPage(); i++ {
		img, err := doc.Image(i)
		if err != nil {
			return nil, fmt.Errorf("error converting page %d: %w", i, err)
		}

		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, fmt.Errorf("error encoding page %d to PNG: %w", i, err)
		}

		images = append(images, base64.StdEncoding.EncodeToString(buf.Bytes()))
	}

	fmt.Printf("Converted %d PDF page(s) to images\n", len(images))
	return images, nil
}
