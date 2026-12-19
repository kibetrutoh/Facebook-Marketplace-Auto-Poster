package utils

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirstAvailableBrowserUsesConfiguredOrder(t *testing.T) {
	tests := []struct {
		name        string
		found       map[string]string
		wantBrowser browserID
		wantPath    string
	}{
		{
			name:        "prefers Chrome over Brave and Edge",
			found:       map[string]string{"google-chrome": "/usr/bin/google-chrome", "brave-browser": "/usr/bin/brave-browser", "microsoft-edge": "/usr/bin/microsoft-edge"},
			wantBrowser: browserChrome,
			wantPath:    "/usr/bin/google-chrome",
		},
		{
			name:        "uses Brave when Chrome is missing",
			found:       map[string]string{"brave-browser": "/usr/bin/brave-browser", "microsoft-edge": "/usr/bin/microsoft-edge"},
			wantBrowser: browserBrave,
			wantPath:    "/usr/bin/brave-browser",
		},
		{
			name:        "uses Edge when Chrome and Brave are missing",
			found:       map[string]string{"microsoft-edge": "/usr/bin/microsoft-edge"},
			wantBrowser: browserEdge,
			wantPath:    "/usr/bin/microsoft-edge",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			browser, path, err := firstAvailableBrowser("linux", func(string) string { return "" }, func(candidate string) (string, error) {
				if found, ok := test.found[candidate]; ok {
					return found, nil
				}
				return "", errors.New("not found")
			})
			if err != nil {
				t.Fatal(err)
			}
			if browser != test.wantBrowser || path != test.wantPath {
				t.Fatalf("firstAvailableBrowser() = (%q, %q), want (%q, %q)", browser, path, test.wantBrowser, test.wantPath)
			}
		})
	}
}

func TestFirstAvailableBrowserFallsBackToRodChromium(t *testing.T) {
	browser, path, err := firstAvailableBrowser("linux", func(string) string { return "" }, func(string) (string, error) {
		return "", errors.New("not found")
	})
	if err != nil {
		t.Fatal(err)
	}
	if browser != browserRod || path != "" {
		t.Fatalf("firstAvailableBrowser() = (%q, %q), want Rod Chromium fallback and empty path", browser, path)
	}
}

func TestBrowserProfileDirectoriesAreSeparate(t *testing.T) {
	root := t.TempDir()
	chrome := browserProfileDir(root, browserChrome)
	edge := browserProfileDir(root, browserEdge)
	brave := browserProfileDir(root, browserBrave)

	if chrome == edge || chrome == brave || edge == brave {
		t.Fatalf("browser profile directories are not isolated: %q, %q, %q", chrome, edge, brave)
	}
	for _, test := range []struct {
		path string
		want string
	}{
		{chrome, filepath.Join(root, "browser_profiles", "chrome")},
		{edge, filepath.Join(root, "browser_profiles", "edge")},
		{brave, filepath.Join(root, "browser_profiles", "brave")},
	} {
		if test.path != test.want {
			t.Errorf("browser profile directory = %q, want %q", test.path, test.want)
		}
	}
}

func TestBrowserCandidatesUseVendorInstallLocations(t *testing.T) {
	getenv := func(key string) string {
		if key == "ProgramFiles" {
			return `C:\Program Files`
		}
		return ""
	}
	tests := []struct {
		browser browserID
		want    string
	}{
		{browserChrome, filepath.Join(`C:\Program Files`, "Google", "Chrome", "Application", "chrome.exe")},
		{browserEdge, filepath.Join(`C:\Program Files`, "Microsoft", "Edge", "Application", "msedge.exe")},
		{browserBrave, filepath.Join(`C:\Program Files`, "BraveSoftware", "Brave-Browser", "Application", "brave.exe")},
	}
	for _, test := range tests {
		candidates := browserCandidates(test.browser, "windows", getenv)
		if !containsString(candidates, test.want) {
			t.Errorf("browserCandidates(%q) does not include %q: %v", test.browser, test.want, candidates)
		}
	}

	for _, candidate := range browserCandidates(browserChrome, "linux", getenv) {
		if strings.Contains(strings.ToLower(candidate), "chromium") {
			t.Errorf("Chrome candidates unexpectedly include standalone Chromium: %q", candidate)
		}
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
