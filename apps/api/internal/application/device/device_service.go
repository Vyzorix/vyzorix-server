package device

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/inbox"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/transaction"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

var (
	ErrDeviceHijack               = errors.New("device registration hijack detected")
	ErrDeviceNotFound             = errors.New("device not found")
	ErrDeviceQuotaExceeded        = errors.New("device quota exceeded for organization")
	ErrEstateQuotaExceeded        = errors.New("estate device quota exceeded")
	ErrDeviceAlreadyApproved      = errors.New("device already approved and registered")
	ErrInvalidLifecycleTransition = errors.New("invalid lifecycle state transition")
)

// Service handles device operations.
type Service struct {
	deviceRepo    device.Repository
	userRepo      user.Repository
	txManager     transaction.TxManager
	logger        *slog.Logger
	statusUpdater DeviceStatusUpdater
	deployConfigs DeployConfigSource
	envOverrides  EnvOverrideSource
	estateLimit   int
	orgLimit      int
}

// DeviceStatusUpdater defines the interface for updating device online status.

type DeviceStatusUpdater interface {
	SetDeviceOnline(deviceID string, online bool)
}

// NewService creates a new DeviceService.
func NewService(
	deviceRepo device.Repository,
	userRepo user.Repository,
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		deviceRepo: deviceRepo,
		userRepo:   userRepo,
		logger:     logger,
	}
}

// WithLimits sets the per-instance device caps. A zero value means unlimited.
func (s *Service) WithLimits(estateLimit, orgLimit int) *Service {
	s.estateLimit = estateLimit
	s.orgLimit = orgLimit
	return s
}

// WithStatusUpdater sets the status updater (typically the hub) for serialized status updates.

func (s *Service) WithStatusUpdater(updater DeviceStatusUpdater) *Service {
	s.statusUpdater = updater
	return s
}

// WithTxManager sets the transaction manager for ACID transactions.
func (s *Service) WithTxManager(txManager transaction.TxManager) *Service {
	s.txManager = txManager
	return s
}

// ApproveDevice transitions a pending device to registered state.
// Returns error if device is not in pending state.
func (s *Service) ApproveDevice(ctx context.Context, deviceID string) error {
	d, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		if errors.Is(err, device.ErrNotFound) {
			return ErrDeviceNotFound
		}
		return err
	}

	// Use domain method to enforce valid transitions.
	if err := d.Approve(); err != nil {
		return ErrInvalidLifecycleTransition
	}

	// Set RegisteredAt when transitioning to registered.
	d.RegisteredAt = time.Now().UnixMilli()
	d.UpdatedAt = time.Now()

	if err := s.deviceRepo.Update(ctx, d); err != nil {
		return err
	}

	return nil
}

// GetStatus retrieves device status.
func (s *Service) GetStatus(ctx context.Context, deviceID string) (*dto.DeviceStatusResponse, error) {
	d, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		if errors.Is(err, device.ErrNotFound) {
			return nil, application.ErrDeviceNotFound
		}

		return nil, err
	}

	return &dto.DeviceStatusResponse{
		DeviceID:    d.ID,
		Online:      d.Online,
		LastSeen:    d.LastSeen,
		AppVersion:  d.AppVersion,
		DeviceClass: d.DeviceClass,
	}, nil
}

// UpdateFCMToken updates the FCM token for a device.
func (s *Service) UpdateFCMToken(ctx context.Context, deviceID, fcmToken string) error {
	return s.deviceRepo.UpdateFCMToken(ctx, deviceID, fcmToken)
}

// SetOnline sets the online status of a device.
func (s *Service) SetOnline(ctx context.Context, deviceID string, online bool) error {
	return s.deviceRepo.SetOnline(ctx, deviceID, online)
}

// List returns a paginated list of devices filtered by organization.
func (s *Service) List(ctx context.Context, orgID string, limit, offset int) (*dto.DeviceListResponse, error) {
	if limit <= 0 {
		limit = 20
	}

	if limit > 100 {
		limit = 100
	}

	devices, total, err := s.deviceRepo.List(ctx, orgID, limit, offset)
	if err != nil {
		return nil, err
	}

	response := &dto.DeviceListResponse{
		Devices: make([]dto.DeviceResponse, len(devices)),
		Pagination: dto.PaginationInfo{
			Total: total,
			Limit: limit,
		},
	}

	for i, d := range devices {
		response.Devices[i] = dto.DeviceResponse{
			ID:           d.ID,
			IMEI:         d.ID,
			DeviceName:   d.DeviceName,
			Model:        d.Model,
			Manufacturer: d.Manufacturer,
			OSVersion:    d.OSVersion,
			AppVersion:   d.AppVersion,
			Status:       d.GetStatus(),
			Online:       d.Online,
			RegisteredAt: d.RegisteredAt,
			LastSeen:     d.LastSeen,
		}
	}

	// Calculate pagination info.
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	response.Pagination.Page = (offset / limit) + 1
	response.Pagination.TotalPages = totalPages

	return response, nil
}

// ListByOrganizationForViewer returns the devices one viewer may see.
func (s *Service) ListByOrganizationForViewer(ctx context.Context, orgID, viewerID string, viewerAdmin, ownerOnly bool, limit, offset int) (*dto.DeviceListResponse, error) {
	limit = clampDeviceLimit(limit)
	devices, total, err := s.deviceRepo.ListByOrganizationPaginatedForViewer(ctx, orgID, viewerID, viewerAdmin, ownerOnly, limit, offset)
	if err != nil {
		return nil, err
	}

	return deviceListResponse(devices, total, limit, offset), nil
}

// ListACL returns the members a device is shared with.
func (s *Service) ListACL(ctx context.Context, deviceID string) ([]*device.ACLEntry, error) {
	return s.deviceRepo.ListACL(ctx, deviceID)
}

// GrantACL shares a device with an active organisation member.
func (s *Service) GrantACL(ctx context.Context, deviceID, orgID, userID, createdBy string) (bool, error) {
	if deviceID == "" || orgID == "" || userID == "" {
		return false, device.ErrNotFound
	}

	return s.deviceRepo.GrantACL(ctx, deviceID, orgID, userID, createdBy)
}

// RevokeACL removes a share.
func (s *Service) RevokeACL(ctx context.Context, deviceID, userID string) (bool, error) {
	return s.deviceRepo.RevokeACL(ctx, deviceID, userID)
}

// HasACL reports whether the user may see the device through a share.
func (s *Service) HasACL(ctx context.Context, deviceID, userID string) (bool, error) {
	if deviceID == "" || userID == "" {
		return false, nil
	}

	return s.deviceRepo.HasACL(ctx, deviceID, userID)
}

// SharedDeviceIDs returns the ids of the devices shared with a viewer.
func (s *Service) SharedDeviceIDs(ctx context.Context, userID string) (map[string]bool, error) {
	return s.deviceRepo.SharedDeviceIDs(ctx, userID)
}

// SetPersonal marks a device personal for its owner.
func (s *Service) SetPersonal(ctx context.Context, orgID, userID, deviceID string, personal bool) error {
	updated, err := s.deviceRepo.SetPersonal(ctx, deviceID, orgID, userID, personal)
	if err != nil {
		return err
	}
	if !updated {
		return device.ErrNotFound
	}

	return nil
}

func clampDeviceLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	if limit > 100 {
		return 100
	}

	return limit
}

func deviceListResponse(devices []*device.Device, total, limit, offset int) *dto.DeviceListResponse {
	response := &dto.DeviceListResponse{
		Devices: make([]dto.DeviceResponse, len(devices)),
		Pagination: dto.PaginationInfo{
			Total: total,
			Limit: limit,
		},
	}
	for i, d := range devices {
		response.Devices[i] = dto.DeviceResponse{
			ID:             d.ID,
			IMEI:           d.ID,
			DeviceName:     d.DeviceName,
			Model:          d.Model,
			Manufacturer:   d.Manufacturer,
			OSVersion:      d.OSVersion,
			AppVersion:     d.AppVersion,
			Status:         d.GetStatus(),
			Online:         d.Online,
			RegisteredAt:   d.RegisteredAt,
			LastSeen:       d.LastSeen,
			DeregisteredAt: d.DeregisteredAt,
			OrganizationID: d.OrganizationID,
		}
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	response.Pagination.Page = (offset / limit) + 1
	response.Pagination.TotalPages = totalPages

	return response
}

// ListByUserEntity returns all devices for a user as domain entities.
func (s *Service) ListByUserEntity(ctx context.Context, userID string) ([]*device.Device, error) {
	return s.deviceRepo.ListByUser(ctx, userID)
}

// Delete deletes a device.
func (s *Service) Delete(ctx context.Context, deviceID string) error {
	return s.deviceRepo.Delete(ctx, deviceID)
}

// GetDevice retrieves a device by ID.
func (s *Service) GetDevice(ctx context.Context, deviceID string) (*device.Device, error) {
	return s.deviceRepo.FindByID(ctx, deviceID)
}

// CountByOrganization returns the total number of devices for an organization.
func (s *Service) CountByOrganizationForViewer(ctx context.Context, orgID, viewerID string, viewerAdmin, ownerOnly bool) (int, error) {
	return s.deviceRepo.CountByOrganizationForViewer(ctx, orgID, viewerID, viewerAdmin, ownerOnly)
}

// DeviceRepo returns the device repository (alias for GetRepo).
func (s *Service) DeviceRepo() device.Repository {
	return s.deviceRepo
}

// ListQuery represents query parameters for listing devices.
type ListQuery struct {
	OrganizationID string
	ViewerID       string
	// SharedDeviceIDs are the personal devices the owner shared with this viewer.
	SharedDeviceIDs map[string]bool
	Status          string
	Tag             string
	Sort            string
	Order           string
	Search          string
	Page            int
	Limit           int
	ViewerAdmin     bool
	// OwnerOnly restricts the list to the viewer's own devices (a guest).
	OwnerOnly bool
}

// sortDevices orders a filtered slice before pagination. Unknown sort keys fall
// back to newest-first so a malformed query never reshuffles the list silently.
func sortDevices(devices []*device.Device, sortBy, order string) {
	if len(devices) < 2 {
		return
	}
	if sortBy == "" {
		sortBy = "created_at"
	}
	desc := order != "asc"

	cmp := func(a, b *device.Device) int {
		switch sortBy {
		case "name":
			return strings.Compare(strings.ToLower(a.DeviceName), strings.ToLower(b.DeviceName))
		case "last_seen":
			return cmpInt64(a.LastSeen, b.LastSeen)
		case "status":
			return cmpBool(a.Online, b.Online)
		case "registered_at":
			return cmpInt64(a.RegisteredAt, b.RegisteredAt)
		default:
			return cmpInt64(a.CreatedAt.UnixMilli(), b.CreatedAt.UnixMilli())
		}
	}

	sort.SliceStable(devices, func(i, j int) bool {
		c := cmp(devices[i], devices[j])
		if desc {
			return c > 0
		}
		return c < 0
	})
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	default:
		return -1
	}
}

// GetDevices returns a paginated list of devices filtered by organization.
func (s *Service) GetDevices(ctx context.Context, query *ListQuery) (*dto.DeviceListResponse, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.Limit < 1 || query.Limit > 100 {
		query.Limit = 20
	}

	offset := (query.Page - 1) * query.Limit

	// Get devices filtered by organization using the paginated method.
	allDevices, _, err := s.deviceRepo.ListByOrganizationPaginated(ctx, query.OrganizationID, 10000, 0)
	if err != nil {
		return nil, err
	}

	// Apply filters.
	filtered := make([]*device.Device, 0, len(allDevices))
	for _, d := range allDevices {
		if query.OwnerOnly && d.UserID != query.ViewerID {
			continue
		}
		if d.Personal && !query.ViewerAdmin && d.UserID != query.ViewerID && !query.SharedDeviceIDs[d.ID] {
			continue
		}
		if matchesListQuery(d, query) {
			filtered = append(filtered, d)
		}
	}

	// Sort before pagination so the page is stable across requests.
	sortDevices(filtered, query.Sort, query.Order)

	// Calculate pagination.
	total := len(filtered)
	totalPages := 0
	if total > 0 {
		totalPages = (total + query.Limit - 1) / query.Limit
	}

	// Apply pagination.
	start := offset
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + query.Limit
	if end > len(filtered) {
		end = len(filtered)
	}
	paged := filtered[start:end]

	// Build response.
	devices := make([]dto.DeviceResponse, 0, len(paged))
	for _, d := range paged {
		devices = append(devices, dto.DeviceResponse{
			ID:           d.ID,
			IMEI:         d.ID,
			DeviceName:   d.DeviceName,
			Model:        d.Model,
			Manufacturer: d.Manufacturer,
			OSVersion:    d.OSVersion,
			AppVersion:   d.AppVersion,
			Status:       d.GetStatus(),
			Online:       d.Online,
			RegisteredAt: d.RegisteredAt,
			LastSeen:     d.LastSeen,
			Tags:         d.Tags,
		})
	}

	return &dto.DeviceListResponse{
		Devices: devices,
		Pagination: dto.PaginationInfo{
			Page:       query.Page,
			Limit:      query.Limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

// matchesListQuery reports whether a device satisfies the status, tag and
// search filters of a device list query.
func matchesListQuery(d *device.Device, query *ListQuery) bool {
	if query.Status != "" && query.Status != "all" {
		switch query.Status {
		case "online":
			if !d.Online {
				return false
			}
		case "offline":
			if d.Online {
				return false
			}
		case "pending":
			if d.RegisteredAt > 0 {
				return false
			}
		}
	}

	if query.Tag != "" && !d.HasTag(query.Tag) {
		return false
	}

	if query.Search == "" {
		return true
	}

	searchLower := toLower(query.Search)
	for _, field := range []string{d.ID, d.DeviceName, d.Model, d.Manufacturer, d.DeviceClass} {
		if contains(toLower(field), searchLower) {
			return true
		}
	}
	return false
}

// SetDeviceTags replaces all tags on a device.
func (s *Service) SetDeviceTags(ctx context.Context, deviceID string, tags []string) error {
	d, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return device.ErrNotFound
	}
	d.Tags = tags
	return s.deviceRepo.Update(ctx, d)
}

// AddDeviceTag adds a single tag to a device (idempotent).
func (s *Service) AddDeviceTag(ctx context.Context, deviceID, tag string) error {
	d, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return device.ErrNotFound
	}
	d.AddTag(tag)
	return s.deviceRepo.Update(ctx, d)
}

// RemoveDeviceTag removes a single tag from a device.
func (s *Service) RemoveDeviceTag(ctx context.Context, deviceID, tag string) error {
	d, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return device.ErrNotFound
	}
	d.RemoveTag(tag)
	return s.deviceRepo.Update(ctx, d)
}

// CheckDeviceQuota verifies the org hasn't exceeded its device quota.
func (s *Service) CheckDeviceQuota(ctx context.Context, orgID string, maxDevices int) error {
	if maxDevices <= 0 {
		maxDevices = s.orgLimit
	}
	if maxDevices <= 0 {
		return nil
	}
	count, err := s.deviceRepo.CountByOrganization(ctx, orgID)
	if err != nil {
		return fmt.Errorf("check device quota: %w", err)
	}
	if count >= maxDevices {
		return ErrDeviceQuotaExceeded
	}
	return nil
}

// CheckEstateQuota enforces the per-instance cap on registered devices across
// every organisation. It is separate from the per-organisation quota so a farm
// instance can raise the estate cap without changing the per-org cap.
func (s *Service) CheckEstateQuota(ctx context.Context, maxDevices int) error {
	if maxDevices <= 0 {
		maxDevices = s.estateLimit
	}
	if maxDevices <= 0 {
		return nil
	}
	count, err := s.deviceRepo.CountAllRegistered(ctx)
	if err != nil {
		return fmt.Errorf("check estate quota: %w", err)
	}
	if count >= maxDevices {
		return ErrEstateQuotaExceeded
	}
	return nil
}

// GetDeviceDetailByOrganization returns detailed device information for an organization.
func (s *Service) GetDeviceDetailByOrganization(ctx context.Context, imei, orgID string) (*dto.DeviceDetailResponse, error) {
	d, err := s.deviceRepo.FindByIMEIAndOrganization(ctx, imei, orgID)
	if err != nil {
		if errors.Is(err, device.ErrNotFound) {
			return nil, device.ErrNotFound
		}
		return nil, err
	}

	resp := s.deviceDetailResponse(d)
	if s.userRepo != nil && d.UserID != "" {
		if owner, ownerErr := s.userRepo.FindByID(ctx, d.UserID); ownerErr == nil && owner != nil {
			resp.OwnerName = owner.Name
			resp.OwnerEmail = owner.Email
		}
	}
	return resp, nil
}

// ReportedAppState returns what a device last reported it installed: the per-app
// digest map and the config version it holds. The digest map is nil when the
// device has never reported app digests, which lets a caller tell "reported none"
// apart from "reported nothing" — the difference between a drifted app and an
// unknown one.
func (s *Service) ReportedAppState(ctx context.Context, imei, orgID string) (map[string]string, *int, error) {
	d, err := s.deviceRepo.FindByIMEIAndOrganization(ctx, imei, orgID)
	if err != nil {
		return nil, nil, err
	}

	return d.ReportedAppDigests, d.ReportedConfigVersion, nil
}

// DeregisterDeviceByOrganization deregisters a device within an organization.
func (s *Service) DeregisterDeviceByOrganization(ctx context.Context, imei, orgID string, hard bool) (*dto.DeregisterResponse, error) {
	// First verify device exists and belongs to this organization.
	_, err := s.deviceRepo.FindByIMEIAndOrganization(ctx, imei, orgID)
	if err != nil {
		if errors.Is(err, device.ErrNotFound) {
			return nil, device.ErrNotFound
		}
		return nil, err
	}

	now := time.Now()
	deregisteredAt := now.UnixMilli()
	retentionUntil := now.Add(30 * 24 * time.Hour).UnixMilli() // 30 days retention.

	if hard {
		// Hard delete - actually remove the device.
		if err := s.deviceRepo.Delete(ctx, imei); err != nil {
			if errors.Is(err, device.ErrNotFound) {
				return nil, device.ErrNotFound
			}
			return nil, err
		}
		return &dto.DeregisterResponse{
			IMEI:           imei,
			Status:         "deleted",
			DeregisteredAt: deregisteredAt,
		}, nil
	}

	// Soft delete - mark as deregistered.
	if err := s.deviceRepo.SoftDelete(ctx, imei, deregisteredAt, retentionUntil); err != nil {
		if errors.Is(err, device.ErrNotFound) {
			return nil, device.ErrNotFound
		}
		return nil, err
	}

	return &dto.DeregisterResponse{
		IMEI:           imei,
		Status:         "deregistered",
		DeregisteredAt: deregisteredAt,
		RetentionUntil: retentionUntil,
	}, nil
}

// deviceDetailResponse creates a DeviceDetailResponse from a Device entity.
func (s *Service) deviceDetailResponse(d *device.Device) *dto.DeviceDetailResponse {
	// Check FCM token validity using domain method.
	fcmValid := d.IsFCMTokenValid()

	// Determine status using domain method.
	status := d.GetStatus()

	resp := &dto.DeviceDetailResponse{
		ID:            d.ID,
		IMEI:          d.ID,
		DeviceName:    d.DeviceName,
		Model:         d.Model,
		Manufacturer:  d.Manufacturer,
		OSVersion:     d.OSVersion,
		AppVersion:    d.AppVersion,
		SecurityPatch: d.SecurityPatch,
		BuildID:       d.BuildID,
		SupportedABIs: d.SupportedABIs,
		Status:        status,
		RegisteredAt:  d.RegisteredAt,
		LastSeen:      d.LastSeen,
		RAMBytes:      d.RAMBytes,
		StorageBytes:  d.StorageBytes,
		APIVersion:    d.APIVersion,
		Tags:          d.Tags,
		OwnerID:       d.UserID,
		Personal:      d.Personal,
		FCMTokenValid: fcmValid,
	}

	return resp
}

// CreateFromInbox creates a device from an approved inbox entry.
func (s *Service) CreateFromInbox(ctx context.Context, entry *inbox.InboxEntry) (*device.Device, error) {
	now := time.Now()
	d := &device.Device{
		ID:                entry.IMEI,
		OrganizationID:    entry.OrganizationID,
		FirebaseInstallID: entry.FirebaseInstallID,
		FCMToken:          entry.FCMToken,
		AppVersion:        entry.AppVersion,
		DeviceClass:       entry.DeviceClass,
		DeviceName:        entry.DeviceName,
		Model:             entry.Model,
		Manufacturer:      entry.Manufacturer,
		OSVersion:         entry.OSVersion,
		UserID:            entry.UserID,
		Online:            false,
		RegisteredAt:      now.UnixMilli(),
		LastSeen:          now.UnixMilli(),
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	createFn := func(ctx context.Context) error {
		existing, findErr := s.deviceRepo.FindByIMEI(ctx, entry.IMEI)
		if findErr != nil && findErr != device.ErrNotFound {
			return fmt.Errorf("failed to check existing device: %w", findErr)
		}
		if findErr := s.handleDeregisteredDevice(ctx, existing); findErr != nil {
			return findErr
		}
		return s.deviceRepo.Create(ctx, d)
	}

	if s.txManager != nil {
		return d, s.txManager.WithTx(ctx, func(txCtx context.Context) error {
			return createFn(txCtx)
		})
	}
	return d, createFn(ctx)
}

// handleDeregisteredDevice handles cleanup when re-registering a previously deregistered device.
func (s *Service) handleDeregisteredDevice(ctx context.Context, existing *device.Device) error {
	if existing == nil {
		return nil
	}
	if existing.IsDeregistered() {
		if err := s.deviceRepo.Delete(ctx, existing.ID); err != nil {
			s.logger.Error("failed to delete old deregistered device",
				"deviceID", existing.ID, "error", err)
			return fmt.Errorf("failed to cleanup old device: %w", err)
		}
		s.logger.Info("deleted old deregistered device", "deviceID", existing.ID)
		return nil
	}
	return ErrDeviceAlreadyApproved
}

// GetDeviceByIMEI retrieves a device by IMEI.
func (s *Service) GetDeviceByIMEI(ctx context.Context, imei string) (*device.Device, error) {
	d, err := s.deviceRepo.FindByIMEI(ctx, imei)
	if err != nil {
		if errors.Is(err, device.ErrNotFound) {
			return nil, ErrDeviceNotFound
		}
		return nil, err
	}
	return d, nil
}

func toLower(s string) string {
	return strings.ToLower(s)
}

func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}

// TransferDevice transfers a device from one organization to another.
// Prerequisites:.
// - Device must be OFFLINE.
// - Actor must have permission in source AND target orgs.
func (s *Service) TransferDevice(ctx context.Context, imei, sourceOrgID, targetOrgID, actorUserID string) error {
	// Get the device.
	d, err := s.deviceRepo.FindByIMEI(ctx, imei)
	if err != nil {
		if errors.Is(err, device.ErrNotFound) {
			return ErrDeviceNotFound
		}
		return err
	}

	// Verify device belongs to source org.
	if d.OrganizationID != sourceOrgID {
		return ErrDeviceNotFound
	}

	// Device must be offline for transfer.
	if d.Online {
		return application.ErrDeviceOnline
	}

	// Update device organization.
	d.OrganizationID = targetOrgID
	d.UpdatedAt = time.Now()

	if err := s.deviceRepo.Update(ctx, d); err != nil {
		return err
	}

	s.logger.Info("device transferred between organizations",
		"imei", imei,
		"from_org", sourceOrgID,
		"to_org", targetOrgID,
		"actor_id", actorUserID,
	)

	return nil
}

// ListDeregisteredByOrganization returns devices retained after deregistration.
func (s *Service) ListDeregisteredByOrganization(ctx context.Context, orgID string) ([]*device.Device, error) {
	if orgID == "" {
		return nil, device.ErrNotFound
	}
	return s.deviceRepo.ListDeregisteredByOrganization(ctx, orgID)
}

// RestoreDevice puts a retained device back into the active estate.
func (s *Service) RestoreDevice(ctx context.Context, imei, orgID string) error {
	if imei == "" || orgID == "" {
		return device.ErrNotFound
	}
	return s.deviceRepo.Restore(ctx, imei, orgID)
}
