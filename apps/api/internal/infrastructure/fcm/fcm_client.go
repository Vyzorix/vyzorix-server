// Package fcm provides Firebase Cloud Messaging integration.
package fcm

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"
)

var (
	ErrDisabled       = errors.New("fcm notifier disabled: FIREBASE_CREDENTIALS is empty")
	ErrFCMCircuitOpen = errors.New("fcm circuit breaker is open")
)

type Client struct {
	log      *slog.Logger
	app      *firebase.App
	projects string
	enabled  bool
	// credsPath is the temp file holding the service-account JSON. It must outlive
	// Init: firebase.App builds its sub-clients lazily, so Messaging() re-reads the
	// credentials file long after Init returned. Deleting it in Init made every send
	// fail with "no such file or directory".
	credsPath string
}

type serviceAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
}

// Init initializes the FCM client with graceful degradation for malformed credentials.

// is returned in a disabled state with a warning logged.
func Init(log *slog.Logger, rawCredentials string) (*Client, error) {
	c := &Client{log: log}

	if rawCredentials == "" {
		log.Warn("fcm disabled; FIREBASE_CREDENTIALS not configured")
		return c, nil
	}

	// Write credentials to a temporary file and use WithAuthCredentialsFile.
	// This is the recommended approach to avoid the deprecated WithCredentialsJSON.
	// by explicitly specifying the credential type as ServiceAccount.
	tmpFile, err := os.CreateTemp("", "fcm-credentials-*.json")
	if err != nil {
		log.Warn("fcm disabled; failed to create temp credentials file", "error", err.Error())
		return c, nil
	}
	tmpPath := tmpFile.Name()

	// Write credentials and close file before using it.
	if _, writeErr := tmpFile.WriteString(rawCredentials); writeErr != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		log.Warn("fcm disabled; failed to write credentials", "error", writeErr.Error())
		return c, nil
	}
	if closeErr := tmpFile.Close(); closeErr != nil {
		_ = os.Remove(tmpPath)
		log.Warn("fcm disabled; failed to close temp credentials file", "error", closeErr.Error())
		return c, nil
	}

	// Use WithAuthCredentialsFile with explicit ServiceAccount type.
	// This validates that the credentials are actually a service account.
	creds := option.WithAuthCredentialsFile(option.ServiceAccount, tmpPath)

	app, err := firebase.NewApp(context.Background(), firebaseConfig(), creds)
	if err != nil {
		_ = os.Remove(tmpPath)

		log.Warn("fcm disabled; malformed FIREBASE_CREDENTIALS - Firebase init failed",
			"error", err.Error(),
			"hint", "Ensure credentials are valid JSON service account file")
		return c, nil
	}

	// The temp file is kept: firebase.App builds its sub-clients lazily, so
	// Messaging() re-reads the credentials long after Init returns. Deleting it
	// here made every send fail with "no such file or directory".
	c.app = app
	c.enabled = true
	c.projects = effectiveProjectID(rawCredentials)
	c.credsPath = tmpPath
	c.log.Info("fcm initialized", "project", c.projects)

	return c, nil
}

// Close removes the temporary credentials file created by Init.
//
// The file is deliberately kept for the life of the client (see credsPath); this
// is where it is finally released.
func (c *Client) Close() error {
	if c == nil || c.credsPath == "" {
		return nil
	}

	err := os.Remove(c.credsPath)
	c.credsPath = ""

	return err
}

func (c *Client) Enabled() bool { return c != nil && c.enabled }

func (c *Client) ProjectID() string {
	if c == nil {
		return ""
	}

	return c.projects
}

func (c *Client) Messaging() *messaging.Client {
	if c == nil || c.app == nil {
		return nil
	}

	client, err := c.app.Messaging(context.Background())
	if err != nil {
		c.log.Error("fcm messaging client", "err", err)
		return nil
	}

	return client
}

func getProjectID(cred string) string {
	var sa serviceAccount
	if err := json.Unmarshal([]byte(cred), &sa); err == nil && sa.ProjectID != "" {
		return sa.ProjectID
	}

	return ""
}

// firebaseConfig targets FIREBASE_PROJECT_ID when it is set.
//
// A service-account key can be minted in one project and granted roles in another
// (which is the only option when an organisation policy forbids key creation in
// the target project). The Admin SDK otherwise sends to the key's own project, so
// the target must be named explicitly or every send goes to the wrong place.
func firebaseConfig() *firebase.Config {
	if p := os.Getenv("FIREBASE_PROJECT_ID"); p != "" {
		return &firebase.Config{ProjectID: p}
	}

	return nil
}

// effectiveProjectID is the project FCM actually targets: FIREBASE_PROJECT_ID when
// set (a key minted elsewhere can be granted roles here), else the key's own.
func effectiveProjectID(cred string) string {
	if p := os.Getenv("FIREBASE_PROJECT_ID"); p != "" {
		return p
	}

	return getProjectID(cred)
}
