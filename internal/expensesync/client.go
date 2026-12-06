package expensesync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

type SyncRequest struct {
	Description         string
	MerchantName        string
	TotalAmount         float64
	Currency            string
	ExpenseDate         string
	PaymentMethod       string
	Scope               string
	PaidBy              string
	Category            string
	PaperlessDocumentID *int
	Metadata            map[string]any
}

type expenseResp struct {
	ID   string `json:"id"`
	Data struct {
		ID string `json:"id"`
	} `json:"data"`
}

func (c *Client) CreateExpense(ctx context.Context, req SyncRequest) (string, error) {
	if c.baseURL == "" || req.TotalAmount <= 0 {
		return "", nil
	}
	currency := req.Currency
	if currency == "" {
		currency = "ARS"
	}
	pm := req.PaymentMethod
	if pm == "" {
		pm = "DEBIT_CARD"
	}
	scope := req.Scope
	if scope == "" {
		scope = "PERSONAL"
	}
	category := req.Category
	if category == "" {
		category = "TRANSPORTE"
	}

	payload := map[string]any{
		"description":   req.Description,
		"merchantName":  req.MerchantName,
		"totalAmount":   req.TotalAmount,
		"currency":      currency,
		"expenseDate":   req.ExpenseDate,
		"paymentMethod": pm,
		"scope":         scope,
		"category":      category,
		"source":        "MANUAL",
	}
	if req.PaidBy != "" {
		payload["paidBy"] = req.PaidBy
	}
	if req.PaperlessDocumentID != nil && *req.PaperlessDocumentID > 0 {
		payload["paperlessDocumentId"] = *req.PaperlessDocumentID
	}
	if len(req.Metadata) > 0 {
		payload["metadata"] = req.Metadata
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/expenses", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("call nest-expenses-api: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("nest-expenses-api returned HTTP %d", resp.StatusCode)
	}
	var out expenseResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", nil
	}
	if out.ID != "" {
		return out.ID, nil
	}
	return out.Data.ID, nil
}
