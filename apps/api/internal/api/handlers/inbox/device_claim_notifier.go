package inbox

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	appnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
)

// DeviceClaimNotifier tells the person who claimed a device that it is now theirs.
//
// Nothing is sent when a device enrolls: at that moment it has no owner and no
// organisation, so the only accounts that could be told are instance
// administrators — people who may have no relationship with that hardware. A
// pending device is therefore silent until its code is entered; the claim is the
// first moment ownership is known, and from then on device alerts route to the
// owner (and to any member the owner grants device notifications) through the
// usual per-organisation permission check.
type DeviceClaimNotifier interface {
	NotifyDeviceClaimed(ctx context.Context, userID, organizationID, deviceID, deviceName string)
}

type deviceClaimNotifier struct {
	svc *appnotification.Service
}

// NewDeviceClaimNotifier builds the notifier. It returns nil when the
// notification service is missing, which leaves claiming working without a
// notification.
func NewDeviceClaimNotifier(svc *appnotification.Service) DeviceClaimNotifier {
	if svc == nil {
		return nil
	}

	return &deviceClaimNotifier{svc: svc}
}

func (n *deviceClaimNotifier) NotifyDeviceClaimed(
	ctx context.Context,
	userID, organizationID, deviceID, deviceName string,
) {
	if n == nil || n.svc == nil || userID == "" {
		return
	}

	label := strings.TrimSpace(deviceName)
	if label == "" {
		label = deviceID
	}

	payload, err := json.Marshal(map[string]any{
		"deviceId":       deviceID,
		"deviceName":     label,
		"organizationId": organizationID,
	})
	if err != nil {
		payload = nil
	}

	// device_online is the closest existing device event: it is permission-checked
	// against devices.notifications.read in the organisation and lands on the
	// Device notifications page, which is exactly where the owner expects it.
	_ = n.svc.SendNotification(ctx, appnotification.EventData{
		EventType:      appnotification.EventTypeDeviceOnline,
		UserID:         userID,
		DeviceID:       deviceID,
		DeviceName:     label,
		OrganizationID: organizationID,
		AlertType:      "Device claimed",
		ErrorMessage: fmt.Sprintf(
			"%s is in your estate. Alerts for it go to you and to any member you grant device notifications.",
			label,
		),
		Payload: string(payload),
	})
}
