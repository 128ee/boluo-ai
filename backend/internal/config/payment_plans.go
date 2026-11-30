package config

import (
	"encoding/json"
	"strings"
)

type PaymentPlan struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Amount      string `json:"amount"`
	Diamonds    int    `json:"diamonds"`
	Recommended bool   `json:"recommended,omitempty"`
}

func DefaultPaymentPlans() []PaymentPlan {
	return []PaymentPlan{
		{Key: "starter", Name: "入门版", Amount: "12.90", Diamonds: 100},
		{Key: "popular", Name: "畅享版", Amount: "55.90", Diamonds: 500, Recommended: true},
		{Key: "pro", Name: "专业版", Amount: "99.90", Diamonds: 1000},
	}
}

func GetPaymentPlans() []PaymentPlan {
	raw := strings.TrimSpace(GetRuntimeSettings().PaymentPlansJSON)
	if raw == "" {
		return DefaultPaymentPlans()
	}
	var plans []PaymentPlan
	if err := json.Unmarshal([]byte(raw), &plans); err != nil || len(plans) == 0 {
		return DefaultPaymentPlans()
	}
	return plans
}

func EncodePaymentPlans(plans []PaymentPlan) (string, error) {
	data, err := json.Marshal(plans)
	return string(data), err
}
