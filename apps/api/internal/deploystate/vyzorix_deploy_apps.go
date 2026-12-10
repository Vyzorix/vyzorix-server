package deploystate

import (
	"sort"
	"strconv"
	"strings"

	libv "github.com/VinnsEdesigner/libv/go"
)

// DesiredArtifact is one artifact reference in a stored config.
type DesiredArtifact struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256,omitempty"`
	URL    string `json:"url,omitempty"`
	Arch   string `json:"arch,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Size   int64  `json:"size,omitempty"`
}

// DesiredApp is one app as the signed config declares it.
type DesiredApp struct {
	Env       map[string]string `json:"env,omitempty"`
	Name      string            `json:"name"`
	Dir       string            `json:"dir,omitempty"`
	Cmd       string            `json:"cmd,omitempty"`
	Expose    string            `json:"expose,omitempty"`
	Secrets   []string          `json:"secrets,omitempty"`
	Artifacts []DesiredArtifact `json:"artifacts,omitempty"`
	EnvKeys   []string          `json:"envKeys,omitempty"`
	Port      int               `json:"port,omitempty"`
	Autostart bool              `json:"autostart"`
	Purge     bool              `json:"purge,omitempty"`
}

// ArtifactDigests returns the app's artifacts as name → sha256, the input to
// AppStateDigest. An artifact without a name or digest is skipped, matching the
// device, which cannot report a digest for one either.
func (a DesiredApp) ArtifactDigests() map[string]string {
	if len(a.Artifacts) == 0 {
		return nil
	}

	out := make(map[string]string, len(a.Artifacts))
	for _, art := range a.Artifacts {
		if art.Name != "" && art.SHA256 != "" {
			out[art.Name] = art.SHA256
		}
	}

	return out
}

// StateDigest is the digest the device reports for this app's artifacts. It is
// the value the device computes in InstalledStateStore.digest, so comparing the
// two answers "is this app the one the config declares?".
func (a DesiredApp) StateDigest() string {
	return AppStateDigest(a.ArtifactDigests())
}

// AppsFromDocument reads the app definitions from a stored vyzorix.v document.
//
// The config is the server's only record of what a device should run. It is read
// with the format's own parser, so the console sees the same app names, commands,
// ports and env keys the device applied.
func AppsFromDocument(document string) []DesiredApp {
	doc, err := libv.Parse(document)
	if err != nil {
		return nil
	}

	var out []DesiredApp
	for _, apps := range doc.Root.Find("device.apps") {
		for _, node := range apps.Children {
			if node.Key() != "app" || len(node.Tokens) < 2 {
				continue
			}
			out = append(out, desiredApp(node))
		}
	}

	return out
}

func desiredApp(node *libv.Node) DesiredApp {
	app := DesiredApp{
		Name: node.Tokens[1],
		Env:  map[string]string{},
	}

	for _, child := range node.Children {
		switch child.Key() {
		case "dir":
			app.Dir = tokenValue(child)
		case "cmd":
			app.Cmd = tokenValue(child)
		case "expose":
			app.Expose = tokenValue(child)
		case "port":
			app.Port, _ = strconv.Atoi(tokenValue(child))
		case "autostart":
			app.Autostart = tokenValue(child) == "true"
		case "purge":
			app.Purge = tokenValue(child) == "true"
		case "env":
			key, value, ok := splitEnv(tokenValue(child))
			if ok {
				app.Env[key] = value
				app.EnvKeys = append(app.EnvKeys, key)
			}
		case "secret":
			if name := tokenValue(child); name != "" {
				app.Secrets = append(app.Secrets, name)
			}
		case "artifact":
			artifact := DesiredArtifact{Name: tokenValue(child)}
			for _, field := range child.Children {
				switch field.Key() {
				case "sha256":
					artifact.SHA256 = tokenValue(field)
				case "url":
					artifact.URL = tokenValue(field)
				case "arch":
					artifact.Arch = tokenValue(field)
				case "kind":
					artifact.Kind = tokenValue(field)
				case "size":
					artifact.Size, _ = strconv.ParseInt(tokenValue(field), 10, 64)
				}
			}
			app.Artifacts = append(app.Artifacts, artifact)
		}
	}

	sort.Strings(app.EnvKeys)
	sort.Strings(app.Secrets)

	return app
}

func tokenValue(node *libv.Node) string {
	if len(node.Tokens) < 2 {
		return ""
	}

	return node.Tokens[1]
}

func splitEnv(raw string) (string, string, bool) {
	equals := strings.IndexByte(raw, '=')
	if equals <= 0 {
		return "", "", false
	}

	return raw[:equals], raw[equals+1:], true
}
