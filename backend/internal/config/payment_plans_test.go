package config

import "testing"

func TestValidateRuntimeSettingsRejectsInvalidPaymentPlans(t *testing.T) {
	validBase, err := EncodePaymentPlans(DefaultPaymentPlans())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		plans string
	}{
		{name: "malformed", plans: "{"},
		{name: "empty", plans: "[]"},
		{name: "duplicate key", plans: `[{"key":"a","name":"A","amount":"1","diamonds":1},{"key":"a","name":"B","amount":"2","diamonds":2}]`},
		{name: "non-positive amount", plans: `[{"key":"a","name":"A","amount":"0","diamonds":1}]`},
		{name: "non-finite amount", plans: `[{"key":"a","name":"A","amount":"NaN","diamonds":1}]`},
		{name: "missing diamonds", plans: `[{"key":"a","name":"A","amount":"1","diamonds":0}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := defaultRuntimeSettings()
			settings.PaymentPlansJSON = tt.plans
			if err := ValidateRuntimeSettings(settings); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	settings := defaultRuntimeSettings()
	settings.PaymentPlansJSON = validBase
	if err := ValidateRuntimeSettings(settings); err != nil {
		t.Fatalf("valid defaults rejected: %v", err)
	}
}

func TestValidateRuntimeSettingsAllowsIndependentSub2APIChannels(t *testing.T) {
	t.Run("image channel only", func(t *testing.T) {
		settings := defaultRuntimeSettings()
		settings.Sub2APIEnabled = true
		settings.Sub2APIImageBaseURL = "https://image.example"
		settings.Sub2APIImageKey = "image-key"
		if err := ValidateRuntimeSettings(settings); err != nil {
			t.Fatalf("valid image-only channel rejected: %v", err)
		}
	})

	t.Run("partial channel", func(t *testing.T) {
		settings := defaultRuntimeSettings()
		settings.Sub2APIEnabled = true
		settings.Sub2APIImageBaseURL = "https://image.example"
		if err := ValidateRuntimeSettings(settings); err == nil {
			t.Fatal("expected incomplete channel to be rejected")
		}
	})

	t.Run("legacy shared channel", func(t *testing.T) {
		settings := defaultRuntimeSettings()
		settings.Sub2APIEnabled = true
		settings.Sub2APIBaseURL = "https://shared.example"
		settings.Sub2APIKey = "shared-key"
		if err := ValidateRuntimeSettings(settings); err != nil {
			t.Fatalf("valid legacy shared channel rejected: %v", err)
		}
	})
}
