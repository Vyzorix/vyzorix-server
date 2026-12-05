package notification

import "testing"

func TestContactPointValidationForPagingChannels(t *testing.T) {
	base := ContactPoint{OrgID: "org-1", Name: "paging", Enabled: true}

	pagerDuty := base
	pagerDuty.Channel = ChannelTypePagerDuty
	if err := pagerDuty.Validate(); err == nil {
		t.Fatal("pagerduty without a connected member must fail")
	}
	pagerDuty.Config = map[string]string{"members": `["user-1"]`}
	if err := pagerDuty.Validate(); err != nil {
		t.Fatalf("pagerduty with a member: %v", err)
	}

	opsgenie := base
	opsgenie.Channel = ChannelTypeOpsgenie
	if err := opsgenie.Validate(); err == nil {
		t.Fatal("opsgenie without a connected member must fail")
	}
	opsgenie.Config = map[string]string{"members": `["user-1"]`}
	if err := opsgenie.Validate(); err != nil {
		t.Fatalf("opsgenie with a member: %v", err)
	}
}
