package payment

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"google-ai-proxy/internal/config"
	"google-ai-proxy/internal/db"
)

type RainbowEpayProvider struct{}

func NewRainbowEpayProvider() *RainbowEpayProvider { return &RainbowEpayProvider{} }

func (p *RainbowEpayProvider) Name() string { return "rainbow_epay" }

func (p *RainbowEpayProvider) CreatePayment(order *db.PaymentOrder) (*PaymentResult, error) {
	baseURL := config.GetRainbowEpayBaseURL()
	key := config.GetRainbowEpayKey()
	if baseURL == "" || key == "" || config.GetRainbowEpayPID() == "" {
		return nil, fmt.Errorf("彩虹易支付配置不完整")
	}
	endpoint, err := url.Parse(baseURL + "/submit.php")
	if err != nil {
		return nil, fmt.Errorf("invalid payment gateway URL: %w", err)
	}
	params := map[string]string{
		"pid":          config.GetRainbowEpayPID(),
		"type":         config.GetRainbowEpayPayType(),
		"out_trade_no": order.OrderNo,
		"notify_url":   config.GetRainbowEpayNotifyURL(),
		"return_url":   config.GetRainbowEpayReturnURL(),
		"name":         fmt.Sprintf("小野AI %s - %d 钻石", order.PlanName, order.Diamonds),
		"money":        order.Amount,
	}
	params["sign"] = sign(params, key)
	params["sign_type"] = "MD5"
	query := endpoint.Query()
	for k, v := range params {
		query.Set(k, v)
	}
	endpoint.RawQuery = query.Encode()
	return &PaymentResult{PaymentURL: endpoint.String()}, nil
}

func (p *RainbowEpayProvider) VerifyNotify(params map[string]string) (bool, error) {
	key := config.GetRainbowEpayKey()
	if key == "" || params["sign"] == "" {
		return false, fmt.Errorf("missing payment key or sign")
	}
	return strings.EqualFold(params["sign"], sign(params, key)), nil
}

func (p *RainbowEpayProvider) QueryOrder(order *db.PaymentOrder) (*QueryResult, error) {
	endpoint, err := url.Parse(config.GetRainbowEpayBaseURL() + "/api.php")
	if err != nil {
		return nil, fmt.Errorf("invalid payment gateway URL: %w", err)
	}
	query := endpoint.Query()
	query.Set("act", "order")
	query.Set("pid", config.GetRainbowEpayPID())
	query.Set("key", config.GetRainbowEpayKey())
	query.Set("out_trade_no", order.OrderNo)
	endpoint.RawQuery = query.Encode()
	resp, err := httpClient.Get(endpoint.String())
	if err != nil {
		return nil, fmt.Errorf("query order failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read query response failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("query returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Code        int    `json:"code"`
		TradeNo     string `json:"trade_no"`
		TradeStatus string `json:"status"`
		Money       string `json:"money"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse query response failed: %w", err)
	}
	if result.Code != 1 {
		return nil, fmt.Errorf("query returned code %d", result.Code)
	}
	status := result.TradeStatus
	if status == "1" {
		status = "TRADE_SUCCESS"
	}
	return &QueryResult{TradeNo: result.TradeNo, TradeStatus: status, Amount: result.Money}, nil
}
