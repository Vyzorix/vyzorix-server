package auth

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/signin"
)

func TestComputeSignInRisk(t *testing.T) {
	history := []signin.Event{
		{IPAddress: "203.0.113.10", CountryCode: "US"},
	}

	if risk := ComputeSignInRisk(nil, "203.0.113.10", "US"); risk.NewIP || risk.NewCountry {
		t.Fatalf("a first sign-in must not be a risk: %+v", risk)
	}
	if risk := ComputeSignInRisk(history, "203.0.113.10", "US"); risk.NewIP || risk.NewCountry {
		t.Fatalf("a known IP and country must not be a risk: %+v", risk)
	}
	if risk := ComputeSignInRisk(history, "198.51.100.7", "US"); !risk.NewIP || risk.NewCountry {
		t.Fatalf("expected only a new IP: %+v", risk)
	}
	if risk := ComputeSignInRisk(history, "203.0.113.10", "DE"); risk.NewIP || !risk.NewCountry {
		t.Fatalf("expected only a new country: %+v", risk)
	}
	if risk := ComputeSignInRisk(history, "", ""); risk.NewIP || risk.NewCountry {
		t.Fatalf("missing IP and country must not be a risk: %+v", risk)
	}
}

func TestComputeSignInRiskIgnoresEmptyHistoryValues(t *testing.T) {
	history := []signin.Event{{IPAddress: "", CountryCode: ""}}

	if risk := ComputeSignInRisk(history, "203.0.113.10", "US"); risk.NewIP || risk.NewCountry {
		t.Fatalf("a history without IP or country has nothing to compare: %+v", risk)
	}
}
