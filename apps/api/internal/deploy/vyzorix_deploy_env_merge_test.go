package deploy

import (
	"strings"
	"testing"

	libv "github.com/VinnsEdesigner/libv/go"
)

const envMergeDoc = `' config
v device dev-1
vv apps
vvv app vfd
vvvv dir /home/apps/vfd
vvvv cmd ./run
vvvv env TZ=UTC
vvvv env LANG=C
vvvv artifact vfd-arm64
vvvvv sha256 aaaa
vvv app wiki
vvvv env TZ=UTC
v version 3
v sig ecdsa-p256 OLD`

func TestMergeEnvOverridesReplacesAndAdds(t *testing.T) {
	merged, err := MergeEnvOverrides(envMergeDoc, map[string]map[string]string{
		"vfd": {"TZ": "Europe/London", "NEW": "a b"},
	})
	if err != nil {
		t.Fatalf("MergeEnvOverrides returned %v", err)
	}

	if strings.Contains(merged, "v sig ") {
		t.Fatal("the stale signature must be stripped before re-signing")
	}
	if !strings.Contains(merged, "vvvv env TZ=Europe/London") {
		t.Fatalf("TZ was not replaced:\n%s", merged)
	}
	if !strings.Contains(merged, `vvvv env NEW="a b"`) {
		t.Fatalf("the new key was not added and quoted:\n%s", merged)
	}
	if !strings.Contains(merged, "vvvv env LANG=C") {
		t.Fatalf("an env key without an override was lost:\n%s", merged)
	}

	// The new key belongs to vfd, so it must land before the next app.
	if strings.Index(merged, "NEW=") > strings.Index(merged, "vvv app wiki") {
		t.Fatalf("the new key was added to the wrong app:\n%s", merged)
	}

	if _, err := libv.Parse(merged); err != nil {
		t.Fatalf("the merged document does not parse: %v\n%s", err, merged)
	}
}

func TestMergeEnvOverridesScopesToTheNamedApp(t *testing.T) {
	merged, err := MergeEnvOverrides(envMergeDoc, map[string]map[string]string{
		"vfd":   {"TZ": "Europe/London"},
		"ghost": {"X": "y"},
	})
	if err != nil {
		t.Fatalf("MergeEnvOverrides returned %v", err)
	}

	wiki := merged[strings.Index(merged, "vvv app wiki"):]
	if !strings.Contains(wiki, "vvvv env TZ=UTC") {
		t.Fatalf("wiki's env must be untouched:\n%s", merged)
	}
	if strings.Contains(merged, "ghost") {
		t.Fatalf("an app the document does not declare must be ignored:\n%s", merged)
	}
}

func TestMergeEnvOverridesNoop(t *testing.T) {
	merged, err := MergeEnvOverrides(envMergeDoc, nil)
	if err != nil {
		t.Fatalf("MergeEnvOverrides returned %v", err)
	}
	if merged != envMergeDoc {
		t.Fatal("empty overrides must return the document unchanged")
	}
}

func TestMergeEnvOverridesRejectsUnquotableValue(t *testing.T) {
	if _, err := MergeEnvOverrides(envMergeDoc, map[string]map[string]string{
		"vfd": {"BAD": `a"b`},
	}); err == nil {
		t.Fatal("a value carrying a quote must be refused, not mangled")
	}
}
