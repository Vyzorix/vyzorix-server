package notification

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	appnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notifications"
	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

// probeChannel is a delivery channel whose availability is fixed for the test.
type probeChannel struct{ available bool }

func (p probeChannel) Send(context.Context, *notificationdomain.ContactPoint, *notificationdomain.Message) error {
	return nil
}

func (p probeChannel) Available() bool { return p.available }

func channelAvailability(t *testing.T, dispatcher *appnotification.Dispatcher) map[string]openapi.DeliveryChannelStatus {
	t.Helper()
	gin.SetMode(gin.TestMode)

	handler := &Handler{dispatcher: dispatcher}
	router := gin.New()
	router.GET("/channels", handler.Channels)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/channels", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var body openapi.DeliveryChannelsResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	byChannel := make(map[string]openapi.DeliveryChannelStatus, len(body.Channels))
	for _, status := range body.Channels {
		byChannel[status.Channel] = status
	}
	return byChannel
}

func TestChannelsReportsUnavailableChannelWithReason(t *testing.T) {
	dispatcher := appnotification.NewDispatcher(nil, nil, map[notificationdomain.ChannelType]notificationdomain.Channel{
		notificationdomain.ChannelTypeEmail:   probeChannel{available: false},
		notificationdomain.ChannelTypeWebhook: probeChannel{available: true},
		notificationdomain.ChannelTypeSlack:   probeChannel{available: true},
	}, nil)

	got := channelAvailability(t, dispatcher)

	email, ok := got["email"]
	if !ok {
		t.Fatal("email missing from the availability response")
	}
	if email.Available {
		t.Fatal("email was reported available, want unavailable")
	}
	if email.Reason == "" {
		t.Fatal("an unavailable channel must carry a reason")
	}
	if !got["webhook"].Available || !got["slack"].Available {
		t.Fatal("webhook and slack should be available")
	}
}

func TestChannelsTreatsUnregisteredChannelAsUnavailable(t *testing.T) {
	dispatcher := appnotification.NewDispatcher(nil, nil, map[notificationdomain.ChannelType]notificationdomain.Channel{
		notificationdomain.ChannelTypeWebhook: probeChannel{available: true},
	}, nil)

	got := channelAvailability(t, dispatcher)

	if got["email"].Available {
		t.Fatal("an unregistered channel must not be reported available")
	}
	if got["email"].Reason == "" {
		t.Fatal("an unregistered channel must carry a reason")
	}
}

func TestChannelsWithoutDispatcherIsAllUnavailable(t *testing.T) {
	got := channelAvailability(t, nil)

	for _, channel := range []string{"email", "webhook", "slack"} {
		status, ok := got[channel]
		if !ok {
			t.Fatalf("%s missing from the availability response", channel)
		}
		if status.Available {
			t.Fatalf("%s reported available without a dispatcher", channel)
		}
		if status.Reason == "" {
			t.Fatalf("%s must carry a reason when unavailable", channel)
		}
	}
}
