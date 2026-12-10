package command

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/deploystate"
	domaincommand "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/deployconfig"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

var envKeyPattern = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

type appCacheEntry struct {
	at       time.Time
	snapshot openapi.HostedAppSnapshot
	stale    bool
}

// ListApps handles GET /v1/device/:imei/apps.
// @Summary      List hosted apps
// @Description  Returns the apps the device declares and the state its supervisor reports, with per-app drift computed from telemetry.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        refresh            query   bool    false  "force a fresh supervisor read"
// @Success      200  {object}  openapi.HostedAppListResult  "apps"
// @Failure      400  {object}  openapi.ErrorResponse  "organization or device missing"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps [get]
func (h *ExecuteHandler) ListApps(c *gin.Context) {
	result, ok := h.buildAppList(c, c.Param("imei"), c.Query("refresh") == "true")
	if !ok {
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetApp handles GET /v1/device/:imei/apps/:name.
// @Summary      Get a hosted app
// @Description  Returns one app's desired config, observed state and drift.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Success      200  {object}  openapi.HostedAppDetailResult  "app"
// @Failure      400  {object}  openapi.ErrorResponse  "organization missing"
// @Failure      404  {object}  openapi.ErrorResponse  "device or app not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name} [get]
func (h *ExecuteHandler) GetApp(c *gin.Context) {
	result, ok := h.buildAppList(c, c.Param("imei"), false)
	if !ok {
		return
	}
	for _, view := range result.Apps {
		if view.Name == c.Param("name") {
			c.JSON(http.StatusOK, openapi.HostedAppDetailResult{
				App:           view,
				DeviceID:      result.DeviceID,
				ConfigVersion: result.ConfigVersion,
				ObservedAt:    result.ObservedAt,
				Stale:         result.Stale,
			})
			return
		}
	}
	_ = c.Error(domainerrors.NewServerError(domainerrors.CodeResourceNotFound, "app not found"))
}

// RefreshApps handles POST /v1/device/:imei/apps/refresh.
// @Summary      Refresh hosted apps
// @Description  Forces a supervisor read and returns the fresh app list.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Success      200  {object}  openapi.HostedAppRefreshResult  "apps"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/refresh [post]
func (h *ExecuteHandler) RefreshApps(c *gin.Context) {
	result, ok := h.buildAppList(c, c.Param("imei"), true)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, openapi.HostedAppRefreshResult(result))
}

func (h *ExecuteHandler) buildAppList(c *gin.Context, imei string, force bool) (openapi.HostedAppListResult, bool) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "organization context required"))
		return openapi.HostedAppListResult{}, false
	}
	if err := h.verifyDeviceInOrganization(c.Request.Context(), imei, orgID); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeResourceNotFound, "device not found"))
		return openapi.HostedAppListResult{}, false
	}

	desired, version := h.desiredApps(c.Request.Context(), imei)
	snapshot, stale, reachable := h.observedSnapshot(c, imei, force)

	desiredByName := map[string]*openapi.HostedAppDesired{}
	desiredDomainByName := map[string]*deploystate.DesiredApp{}
	for i := range desired {
		desiredByName[desired[i].Name] = toOpenAPIDesired(desired[i])
		desiredDomainByName[desired[i].Name] = &desired[i]
	}
	observedByName := map[string]*openapi.HostedAppSnapshotApp{}
	for i := range snapshot.Apps {
		observedByName[snapshot.Apps[i].Name] = &snapshot.Apps[i]
	}

	// Drift is computed from the app digests the device reports on its telemetry
	// heartbeat, not from the live snapshot (which carries state, not bytes).
	// ReportedAppDigests is nil until the device has reported at least once, and
	// that nil is the difference between "drifted" and "we do not know yet".
	var reported deploystate.Reported
	if h.deviceService != nil {
		if digests, reportedVersion, err := h.deviceService.ReportedAppState(c.Request.Context(), imei, orgID); err == nil {
			reported.AppDigests = digests
			reported.ReportedState = digests != nil
			if reportedVersion != nil {
				reported.Version = *reportedVersion
			}
		}
	}

	names := make([]string, 0, len(desiredByName)+len(observedByName))
	for name := range desiredByName {
		names = append(names, name)
	}
	for name := range observedByName {
		if _, ok := desiredByName[name]; !ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	views := make([]openapi.HostedAppView, 0, len(names))
	for _, name := range names {
		views = append(views, openapi.HostedAppView{
			Name:     name,
			Desired:  desiredByName[name],
			Observed: toObserved(observedByName[name]),
			Drift:    appDrift(name, desiredDomainByName[name], reported),
			Actions:  appActions(observedByName[name]),
		})
	}

	return openapi.HostedAppListResult{
		DeviceID:      imei,
		ConfigVersion: version,
		ObservedAt:    snapshot.ObservedAt,
		Stale:         stale,
		Supervisor: &openapi.HostedAppSupervisor{
			Reachable:            reachable,
			RedactionSpecVersion: 1,
		},
		Apps: views,
	}, true
}

// appDrift compares one app's desired artifact digest with what the device last
// reported on telemetry. An app the server does not declare has nothing to
// compare, so it reads as unknown rather than healthy.
func appDrift(name string, desired *deploystate.DesiredApp, reported deploystate.Reported) *openapi.HostedAppDrift {
	if desired == nil {
		return &openapi.HostedAppDrift{
			State:  string(deploystate.DriftUnknown),
			Detail: "this app is not in the stored config",
		}
	}

	drift := deploystate.CompareApp(name, desired.StateDigest(), reported)

	return &openapi.HostedAppDrift{State: string(drift.State), Detail: drift.Detail}
}

func toOpenAPIDesired(app deploystate.DesiredApp) *openapi.HostedAppDesired {
	out := &openapi.HostedAppDesired{
		Name:      app.Name,
		Dir:       app.Dir,
		Cmd:       app.Cmd,
		Expose:    app.Expose,
		Port:      app.Port,
		Autostart: app.Autostart,
		Purge:     app.Purge,
		EnvKeys:   app.EnvKeys,
		Secrets:   app.Secrets,
	}
	for _, artifact := range app.Artifacts {
		size := artifact.Size
		out.Artifacts = append(out.Artifacts, openapi.HostedAppDesiredArtifact{
			Name:   artifact.Name,
			Sha256: artifact.SHA256,
			URL:    artifact.URL,
			Arch:   artifact.Arch,
			Kind:   artifact.Kind,
			Size:   &size,
		})
	}
	return out
}

func toObserved(app *openapi.HostedAppSnapshotApp) *openapi.HostedAppObserved {
	if app == nil {
		return nil
	}
	return &openapi.HostedAppObserved{
		State:       app.State,
		StartedAt:   app.StartedAt,
		Restarts:    app.Restarts,
		LastExit:    app.LastExit,
		NextStartAt: app.NextStartAt,
		Port:        app.Port,
		Autostart:   app.Autostart,
		Exposure:    app.Exposure,
	}
}

func (h *ExecuteHandler) desiredApps(ctx context.Context, imei string) ([]deploystate.DesiredApp, int) {
	if h.deployConfigs == nil {
		return nil, 0
	}
	record, err := h.deployConfigs.CurrentForDevice(ctx, imei)
	if err != nil {
		if errors.Is(err, deployconfig.ErrNotFound) {
			return nil, 0
		}
		return nil, 0
	}
	return deploystate.AppsFromDocument(record.Document), record.Version
}

func (h *ExecuteHandler) observedSnapshot(c *gin.Context, imei string, force bool) (openapi.HostedAppSnapshot, bool, bool) {
	h.appCacheMu.Lock()
	entry, cached := h.appCache[imei]
	h.appCacheMu.Unlock()

	if !force && cached && time.Since(entry.at) < 30*time.Second {
		return entry.snapshot, entry.stale, true
	}

	status, _, ok := h.dispatchAppAndWait(c, imei, domaincommand.TypeAppList, map[string]any{}, 8*time.Second)
	if !ok {
		if cached {
			return entry.snapshot, true, true
		}
		return openapi.HostedAppSnapshot{}, true, false
	}

	var snapshot openapi.HostedAppSnapshot
	if err := json.Unmarshal([]byte(status.Result), &snapshot); err != nil {
		if cached {
			return entry.snapshot, true, true
		}
		return openapi.HostedAppSnapshot{}, true, false
	}

	h.appCacheMu.Lock()
	if h.appCache == nil {
		h.appCache = map[string]appCacheEntry{}
	}
	h.appCache[imei] = appCacheEntry{at: time.Now(), snapshot: snapshot}
	h.appCacheMu.Unlock()

	return snapshot, false, true
}

func appActions(observed *openapi.HostedAppSnapshotApp) []string {
	actions := []string{"logs", "events"}
	if observed == nil {
		return actions
	}
	switch observed.State {
	case "running":
		actions = append(actions, "stop", "restart")
	case "backoff":
		actions = append(actions, "stop")
	default:
		actions = append(actions, "start")
	}
	if observed.Exposure == nil || observed.Exposure.Mode == "not_exposed" {
		actions = append(actions, "expose")
	} else {
		actions = append(actions, "unexpose")
	}
	return actions
}

// FetchAppLogs handles GET /v1/device/:imei/apps/:name/logs.
// @Summary      Read app logs
// @Description  Returns the app's recent output, redacted by the supervisor.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Param        lines              query   int     false  "line count (1-1000, default 200)"
// @Success      200  {object}  openapi.HostedAppLogsResult  "logs"
// @Success      202  {object}  openapi.HostedAppLogsResult  "pending"
// @Failure      400  {object}  openapi.ErrorResponse  "organization missing"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/logs [get]
func (h *ExecuteHandler) FetchAppLogs(c *gin.Context) {
	name := c.Param("name")
	lines := 200
	if raw := c.Query("lines"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			lines = parsed
		}
	}
	if lines < 1 {
		lines = 1
	}
	if lines > 1000 {
		lines = 1000
	}

	status, dispatchID, ok := h.dispatchAppAndWait(c, c.Param("imei"), domaincommand.TypeAppLogs,
		map[string]any{"app": name, "lines": lines}, 15*time.Second)
	if !ok {
		c.JSON(http.StatusAccepted, openapi.HostedAppLogsResult{
			App:        name,
			Status:     "pending",
			DispatchID: dispatchID,
		})
		return
	}
	result := openapi.HostedAppLogsResult{App: name, DispatchID: dispatchID}
	if status.Status == string(domaincommand.StatusFailed) {
		result.Status = "failed"
		result.Error = status.FailureReason
		c.JSON(http.StatusOK, result)
		return
	}
	if err := json.Unmarshal([]byte(status.Result), &result); err != nil {
		result = openapi.HostedAppLogsResult{App: name, Output: status.Result, DispatchID: dispatchID}
	}
	result.App = name
	result.DispatchID = dispatchID
	c.JSON(http.StatusOK, result)
}

// ListAppEvents handles GET /v1/device/:imei/apps/:name/events.
// @Summary      List app events
// @Description  Returns the app's start, stop and exit event timeline.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Param        limit              query   int     false  "limit (1-200, default 50)"
// @Param        before             query   string  false  "pagination cursor"
// @Success      200  {object}  openapi.HostedAppEventsResult  "events"
// @Success      202  {object}  openapi.HostedAppEventsResult  "pending"
// @Failure      400  {object}  openapi.ErrorResponse  "organization missing"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/events [get]
func (h *ExecuteHandler) ListAppEvents(c *gin.Context) {
	name := c.Param("name")
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 200 {
		limit = 200
	}
	args := map[string]any{"app": name, "limit": limit}
	if before := c.Query("before"); before != "" {
		args["before"] = before
	}

	status, dispatchID, ok := h.dispatchAppAndWait(c, c.Param("imei"), domaincommand.TypeAppEvents, args, 10*time.Second)
	if !ok {
		c.JSON(http.StatusAccepted, openapi.HostedAppEventsResult{
			App:        name,
			Status:     "pending",
			DispatchID: dispatchID,
		})
		return
	}
	result := openapi.HostedAppEventsResult{App: name, DispatchID: dispatchID}
	if status.Status == string(domaincommand.StatusFailed) {
		result.Status = "failed"
		c.JSON(http.StatusOK, result)
		return
	}
	if err := json.Unmarshal([]byte(status.Result), &result); err != nil {
		result = openapi.HostedAppEventsResult{App: name, DispatchID: dispatchID}
	}
	result.App = name
	result.DispatchID = dispatchID
	c.JSON(http.StatusOK, result)
}

// GetAppEnv handles GET /v1/device/:imei/apps/:name/env.
// @Summary      Read app environment
// @Description  Returns the app's environment, with secret values redacted.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Success      200  {object}  openapi.HostedAppEnvResult  "environment"
// @Success      202  {object}  openapi.HostedAppEnvResult  "pending"
// @Failure      400  {object}  openapi.ErrorResponse  "organization missing"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/env [get]
func (h *ExecuteHandler) GetAppEnv(c *gin.Context) {
	name := c.Param("name")
	status, dispatchID, ok := h.dispatchAppAndWait(c, c.Param("imei"), domaincommand.TypeAppEnv,
		map[string]any{"app": name}, 10*time.Second)
	if !ok {
		c.JSON(http.StatusAccepted, openapi.HostedAppEnvResult{
			App:        name,
			Status:     "pending",
			DispatchID: dispatchID,
		})
		return
	}
	result := openapi.HostedAppEnvResult{App: name, DispatchID: dispatchID}
	if status.Status == string(domaincommand.StatusFailed) {
		result.Status = "failed"
		c.JSON(http.StatusOK, result)
		return
	}
	var raw struct {
		Env        map[string]string         `json:"env"`
		Secrets    []string                  `json:"secrets"`
		Vars       []openapi.HostedAppEnvVar `json:"vars"`
		Redacted   bool                      `json:"redacted"`
		Redactions int                       `json:"redactions"`
	}
	if err := json.Unmarshal([]byte(status.Result), &raw); err != nil {
		result.Status = "failed"
	} else if len(raw.Vars) > 0 {
		result.Vars = raw.Vars
	} else {
		keys := make([]string, 0, len(raw.Env))
		for key := range raw.Env {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			result.Vars = append(result.Vars, openapi.HostedAppEnvVar{Key: key, Value: raw.Env[key], Source: "manifest"})
		}
		for _, key := range raw.Secrets {
			result.Vars = append(result.Vars, openapi.HostedAppEnvVar{Key: key, Secret: true, Source: "secret"})
		}
		result.Redacted = raw.Redacted
		result.Redactions = raw.Redactions
	}
	result.App = name
	result.DispatchID = dispatchID
	c.JSON(http.StatusOK, result)
}

// AppControl handles POST /v1/device/:imei/apps/:name/{start,stop,restart}.
// AppStart handles POST /v1/device/:imei/apps/:name/start.
// @Summary      Start a hosted app
// @Description  Dispatches APP_START to the device. The operation completes asynchronously; poll the command status.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Success      202  {object}  openapi.HostedAppControlResult  "accepted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/start [post]
func (h *ExecuteHandler) AppStart(c *gin.Context) { h.appControl(c, "start") }

// AppStop handles POST /v1/device/:imei/apps/:name/stop.
// @Summary      Stop a hosted app
// @Description  Dispatches APP_STOP to the device. The operation completes asynchronously; poll the command status.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Success      202  {object}  openapi.HostedAppControlResult  "accepted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/stop [post]
func (h *ExecuteHandler) AppStop(c *gin.Context) { h.appControl(c, "stop") }

// AppRestart handles POST /v1/device/:imei/apps/:name/restart.
// @Summary      Restart a hosted app
// @Description  Dispatches APP_RESTART to the device. The operation completes asynchronously; poll the command status.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Success      202  {object}  openapi.HostedAppControlResult  "accepted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/restart [post]
func (h *ExecuteHandler) AppRestart(c *gin.Context) { h.appControl(c, "restart") }

func (h *ExecuteHandler) appControl(c *gin.Context, action string) {
	action = strings.ToLower(action)
	var commandName string
	switch action {
	case "start":
		commandName = domaincommand.TypeAppStart
	case "stop":
		commandName = domaincommand.TypeAppStop
	case "restart":
		commandName = domaincommand.TypeAppRestart
	default:
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "action must be start, stop or restart"))
		return
	}

	dispatchID, delivery, ok := h.dispatchAppCommand(c, c.Param("imei"), commandName, map[string]any{"app": c.Param("name")})
	if !ok {
		return
	}
	c.JSON(http.StatusAccepted, openapi.HostedAppControlResult{
		DispatchID: dispatchID,
		Command:    commandName,
		App:        c.Param("name"),
		Status:     "pending",
		Delivery:   delivery,
	})
}

// AppExpose handles POST /v1/device/:imei/apps/:name/expose.
// @Summary      Expose a hosted app
// @Description  Exposes the app on a loopback or LAN bind. Requires a step-up proof for app-expose.
// @Tags         hosted-apps
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Param        body               body    openapi.HostedAppExposeRequest  false  "exposure bind"
// @Success      200  {object}  openapi.HostedAppExposeResult  "exposed"
// @Success      202  {object}  openapi.HostedAppExposeResult  "pending"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      428  {object}  openapi.ErrorResponse  "step-up required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/expose [post]
func (h *ExecuteHandler) AppExpose(c *gin.Context) {
	name := c.Param("name")
	var body openapi.HostedAppExposeRequest
	_ = c.ShouldBindJSON(&body)
	bind := "loopback"
	if body.Bind != nil && *body.Bind != "" {
		bind = *body.Bind
	}
	if bind != "loopback" && bind != "lan" {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "bind must be loopback or lan"))
		return
	}

	status, dispatchID, ok := h.dispatchAppAndWait(c, c.Param("imei"), domaincommand.TypeAppExpose,
		map[string]any{"app": name, "bind": bind}, 15*time.Second)
	if !ok {
		c.JSON(http.StatusAccepted, openapi.HostedAppExposeResult{
			App:        name,
			Status:     "pending",
			DispatchID: dispatchID,
		})
		return
	}
	result := openapi.HostedAppExposeResult{App: name, DispatchID: dispatchID}
	if status.Status == string(domaincommand.StatusFailed) {
		result.Status = "failed"
		c.JSON(http.StatusOK, result)
		return
	}
	if err := json.Unmarshal([]byte(status.Result), &result); err != nil {
		result = openapi.HostedAppExposeResult{App: name, DispatchID: dispatchID}
	}
	result.App = name
	result.DispatchID = dispatchID
	c.JSON(http.StatusOK, result)
}

// AppUnexpose handles POST /v1/device/:imei/apps/:name/unexpose.
// @Summary      Unexpose a hosted app
// @Description  Dispatches APP_UNEXPOSE to the device.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Success      202  {object}  openapi.HostedAppControlResult  "accepted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/unexpose [post]
func (h *ExecuteHandler) AppUnexpose(c *gin.Context) {
	dispatchID, delivery, ok := h.dispatchAppCommand(c, c.Param("imei"), domaincommand.TypeAppUnexpose,
		map[string]any{"app": c.Param("name")})
	if !ok {
		return
	}
	c.JSON(http.StatusAccepted, openapi.HostedAppControlResult{
		DispatchID: dispatchID,
		Command:    domaincommand.TypeAppUnexpose,
		App:        c.Param("name"),
		Status:     "pending",
		Delivery:   delivery,
	})
}

// PutAppEnv handles PUT /v1/device/:imei/apps/:name/env.
// @Summary      Write app environment
// @Description  Applies plain environment variables to the app and folds them into the signed config. Secret values are refused.
// @Tags         hosted-apps
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Param        body               body    openapi.SetHostedAppEnvRequest  true   "environment values"
// @Success      200  {object}  openapi.HostedAppEnvWriteResult  "applied"
// @Success      202  {object}  openapi.HostedAppEnvWriteResult  "pending"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/env [put]
func (h *ExecuteHandler) PutAppEnv(c *gin.Context) {
	name := c.Param("name")
	var body openapi.SetHostedAppEnvRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "invalid request"))
		return
	}

	env := map[string]string{}
	for _, variable := range body.Vars {
		if !envKeyPattern.MatchString(variable.Key) || len(variable.Key) > 64 {
			_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "invalid env key "+variable.Key))
			return
		}
		if variable.Secret {
			_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed,
				"secret env values are written through the deploy secret channel, not this endpoint"))
			return
		}
		if len(variable.Value) > 8*1024 {
			_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "env value too large"))
			return
		}
		// The override is folded into the signed vyzorix.v document, whose quoting
		// cannot carry a quote or newline. Refuse it here rather than accept an
		// override the config merge would later drop.
		if strings.ContainsAny(variable.Value, "\"\n\r") {
			_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "env value cannot contain quotes or newlines"))
			return
		}
		env[variable.Key] = variable.Value
	}

	restart := true
	if body.Restart != nil {
		restart = *body.Restart
	}

	status, dispatchID, ok := h.dispatchAppAndWait(c, c.Param("imei"), domaincommand.TypeAppEnvSet,
		map[string]any{"app": name, "env": env, "restart": restart}, 15*time.Second)
	if !ok {
		c.JSON(http.StatusAccepted, openapi.HostedAppEnvWriteResult{
			App:        name,
			Status:     "pending",
			DispatchID: dispatchID,
		})
		return
	}
	if h.hostedApps != nil {
		for key, value := range env {
			_ = h.hostedApps.SetEnvOverride(c.Request.Context(), c.Param("imei"), name, key, value)
		}
	}
	result := openapi.HostedAppEnvWriteResult{App: name, DispatchID: dispatchID, Applied: true, Restarted: restart}
	if status.Status == string(domaincommand.StatusFailed) {
		result.Status = "failed"
		result.Applied = false
	}
	c.JSON(http.StatusOK, result)
}

// DeleteAppEnv handles DELETE /v1/device/:imei/apps/:name/env/:key.
// @Summary      Remove an environment override
// @Description  Removes a console-set environment override. A value that came from the manifest returns on the next apply.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Param        key                path    string  true   "environment key"
// @Success      204  "No Content"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/env/{key} [delete]
func (h *ExecuteHandler) DeleteAppEnv(c *gin.Context) {
	if h.hostedApps == nil {
		c.Status(http.StatusNoContent)
		return
	}
	if err := h.hostedApps.DeleteEnvOverride(c.Request.Context(), c.Param("imei"), c.Param("name"), c.Param("key")); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeInternalServerError, "could not remove the override"))
		return
	}
	c.Status(http.StatusNoContent)
}

// GetAppSettings handles GET /v1/device/:imei/apps/:name/settings.
// @Summary      Read app settings
// @Description  Returns the app's environment apply mode and step-up mode.
// @Tags         hosted-apps
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Success      200  {object}  openapi.HostedAppSettings  "settings"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/settings [get]
func (h *ExecuteHandler) GetAppSettings(c *gin.Context) {
	if h.hostedApps == nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeInternalServerError, "app settings are not configured"))
		return
	}
	settings, err := h.hostedApps.GetSettings(c.Request.Context(), c.Param("imei"), c.Param("name"))
	if err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeInternalServerError, "could not read app settings"))
		return
	}
	c.JSON(http.StatusOK, openapi.HostedAppSettings{
		App:           settings.App,
		EnvApplyMode:  settings.EnvApplyMode,
		EnvStepUpMode: settings.EnvStepUpMode,
		Defaults: &openapi.HostedAppSettingsDefaults{
			EnvApplyMode:  "restart",
			EnvStepUpMode: "deploy_policy",
		},
		CanEdit: true,
	})
}

// PatchAppSettings handles PATCH /v1/device/:imei/apps/:name/settings.
// @Summary      Update app settings
// @Description  Updates the app's environment apply mode and step-up mode.
// @Tags         hosted-apps
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        imei               path    string  true   "device id"
// @Param        name               path    string  true   "app name"
// @Param        body               body    openapi.PatchHostedAppSettingsRequest  true  "settings"
// @Success      200  {object}  openapi.HostedAppSettings  "settings"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/apps/{name}/settings [patch]
func (h *ExecuteHandler) PatchAppSettings(c *gin.Context) {
	if h.hostedApps == nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeInternalServerError, "app settings are not configured"))
		return
	}
	var body openapi.PatchHostedAppSettingsRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "invalid request"))
		return
	}
	settings, err := h.hostedApps.GetSettings(c.Request.Context(), c.Param("imei"), c.Param("name"))
	if err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeInternalServerError, "could not read app settings"))
		return
	}
	if body.EnvApplyMode != nil {
		if *body.EnvApplyMode != "restart" && *body.EnvApplyMode != "save_only" {
			_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "envApplyMode must be restart or save_only"))
			return
		}
		settings.EnvApplyMode = *body.EnvApplyMode
	}
	if body.EnvStepUpMode != nil {
		if *body.EnvStepUpMode != "always" && *body.EnvStepUpMode != "deploy_policy" {
			_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "envStepUpMode must be always or deploy_policy"))
			return
		}
		settings.EnvStepUpMode = *body.EnvStepUpMode
	}
	if err := h.hostedApps.SaveSettings(c.Request.Context(), settings); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeInternalServerError, "could not save app settings"))
		return
	}
	c.JSON(http.StatusOK, openapi.HostedAppSettings{
		App:           settings.App,
		EnvApplyMode:  settings.EnvApplyMode,
		EnvStepUpMode: settings.EnvStepUpMode,
		Defaults: &openapi.HostedAppSettingsDefaults{
			EnvApplyMode:  "restart",
			EnvStepUpMode: "deploy_policy",
		},
		CanEdit: true,
	})
}

func (h *ExecuteHandler) dispatchAppCommand(c *gin.Context, imei, commandName string, args map[string]any) (string, string, bool) {
	req := commandRequest{Command: commandName, Args: args, Nonce: uuid.NewString()}
	if verr := h.validateCommandRequest(imei, req.Command, req.Nonce); verr != nil {
		_ = c.Error(verr)
		return "", "", false
	}
	if !h.authorizeCommand(c, req, imei) {
		return "", "", false
	}
	cmdResp, frame, err := h.sendCommandAndBuildFrame(c, imei, req)
	if err != nil {
		return "", "", false
	}
	delivery := h.deliverCommand(c, imei, frame, cmdResp)

	return cmdResp.DispatchID, delivery, true
}

func (h *ExecuteHandler) dispatchAppAndWait(c *gin.Context, imei, commandName string, args map[string]any, timeout time.Duration) (*dto.CommandStatusResponse, string, bool) {
	dispatchID, _, ok := h.dispatchAppCommand(c, imei, commandName, args)
	if !ok {
		return nil, "", false
	}

	deadline := time.Now().Add(timeout)
	for {
		status, err := h.commandService.GetCommandByDispatchID(c.Request.Context(), dispatchID)
		if err == nil && status != nil &&
			(status.Status == string(domaincommand.StatusCompleted) || status.Status == string(domaincommand.StatusFailed)) {
			return status, dispatchID, true
		}
		if time.Now().After(deadline) {
			return nil, dispatchID, false
		}
		select {
		case <-c.Request.Context().Done():
			return nil, dispatchID, false
		case <-time.After(250 * time.Millisecond):
		}
	}
}
