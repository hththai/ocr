package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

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

type OllamaRequest struct {
	Model  string   `json:"model"`
	Prompt string   `json:"prompt"`
	Images []string `json:"images"`
	Stream bool     `json:"stream"`
}

type OllamaResponse struct {
	Response string `json:"response"`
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
	inputPath := "input/invoice_3600919.pdf"

	images, err := loadImages(inputPath)
	if err != nil {
		fmt.Println("Error loading file:", err)
		return
	}

	reqBody := OllamaRequest{
		Model:  "llama3.2-vision",
		Prompt: prompt,
		Images: images,
		Stream: false,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		fmt.Println("Error encoding request:", err)
		return
	}

	fmt.Println("Processing with llama3.2-vision...")
	resp, err := http.Post("http://localhost:11434/api/generate", "application/json", bytes.NewReader(jsonBody))
	if err != nil {
		fmt.Println("Error calling Ollama (is it running?):", err)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Println("Error reading response:", err)
		return
	}

	var ollamaResp OllamaResponse
	if err := json.Unmarshal(body, &ollamaResp); err != nil {
		fmt.Println("Error parsing Ollama response:", err)
		return
	}

	// Try to parse as Invoice for clean output
	var invoice Invoice
	if err := json.Unmarshal([]byte(ollamaResp.Response), &invoice); err != nil {
		fmt.Println("Raw response (could not parse as JSON):")
		fmt.Println(ollamaResp.Response)
		return
	}

	jsonData, err := json.MarshalIndent(invoice, "", "  ")
	if err != nil {
		fmt.Println(err)
		return
	}

	outputPath := "output/invoice.json"
	if err := os.MkdirAll("output", 0755); err != nil {
		fmt.Println("Error creating output directory:", err)
		return
	}
	if err := os.WriteFile(outputPath, jsonData, 0644); err != nil {
		fmt.Println("Error writing file:", err)
		return
	}
	fmt.Println("Saved to", outputPath)
	fmt.Println(string(jsonData))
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
