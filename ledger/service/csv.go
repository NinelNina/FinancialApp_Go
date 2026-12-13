package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

func ParseCSV(ctx context.Context, data []byte) ([]ImportItem, error) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil || len(header) != 4 || strings.Join(header, ",") != "amount,category,description,date" {
		return nil, ValidationError{Message: "expected CSV header: amount,category,description,date"}
	}
	var items []ImportItem
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ValidationError{Message: "invalid CSV syntax"}
		}
		items = append(items, parseRow(row))
	}
	return items, nil
}

func parseRow(row []string) ImportItem {
	if len(row) != 4 {
		return ImportItem{ParseError: ValidationError{Message: "expected 4 fields"}}
	}
	amount, err := strconv.ParseFloat(row[0], 64)
	if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return ImportItem{ParseError: ValidationError{Message: "invalid amount"}}
	}
	date, err := time.Parse(time.DateOnly, row[3])
	if err != nil || date.Year() == 0 {
		return ImportItem{ParseError: ValidationError{Message: "invalid date"}}
	}
	return ImportItem{Transaction: Transaction{Amount: amount, Category: row[1], Description: row[2], Date: date}}
}

func csvText(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed != "" && strings.ContainsAny(trimmed[:1], "=+-@") {
		return "'" + s
	}
	return s
}

func EncodeCSV(ctx context.Context, transactions []Transaction) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	writer.Write([]string{"amount", "category", "description", "date"})
	for _, t := range transactions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		writer.Write([]string{strconv.FormatFloat(t.Amount, 'f', 2, 64), csvText(t.Category), csvText(t.Description), t.Date.Format(time.DateOnly)})
	}
	writer.Flush()
	return buf.Bytes(), writer.Error()
}
