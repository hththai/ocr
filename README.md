# go-ocr

A CLI tool that extracts structured invoice data from PDFs and images using the Anthropic Claude API.

## Setup

```bash
cp config.example.json config.json
```

Edit `config.json` with your Anthropic API key and file paths:

```json
{
  "anthropic_api_key": "your-api-key-here",
  "input_path": "input/invoice.pdf",
  "output_dir": "output"
}
```

## Usage

```bash
go build -o go-ocr && ./go-ocr
```

The tool processes the input file and saves:
- Structured JSON invoice data to `<output_dir>/<filename>.json`
- Raw API response to `<output_dir>/raw_response.txt`

## Git Hooks

This project uses [lefthook](https://github.com/evilmartians/lefthook) for git hooks.

```bash
brew install lefthook
lefthook install
```

Pre-commit hooks run `gofmt`, `go vet`, and `go build` automatically.
