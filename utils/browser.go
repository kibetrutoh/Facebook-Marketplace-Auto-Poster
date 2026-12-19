package utils

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

type browserID string

const (
	browserChrome browserID = "chrome"
	browserEdge   browserID = "edge"
	browserBrave  browserID = "brave"
	browserRod    browserID = "chromium"
)

func selectBrowser() (browserID, string, error) {
	return firstAvailableBrowser(runtime.GOOS, os.Getenv, exec.LookPath)
}

func firstAvailableBrowser(goos string, getenv func(string) string, lookPath func(string) (string, error)) (browserID, string, error) {
	for _, browser := range []browserID{browserChrome, browserBrave, browserEdge} {
		for _, candidate := range browserCandidates(browser, goos, getenv) {
			if path, err := lookPath(candidate); err == nil {
				return browser, path, nil
			}
		}
	}
	return browserRod, "", nil
}

func browserProfileDir(root string, browser browserID) string {
	return filepath.Join(root, "browser_profiles", string(browser))
}

func browserCandidates(browser browserID, goos string, getenv func(string) string) []string {
	switch goos {
	case "windows":
		return windowsBrowserCandidates(browser, getenv)
	case "darwin":
		return macBrowserCandidates(browser, getenv)
	default:
		return linuxBrowserCandidates(browser)
	}
}

func windowsBrowserCandidates(browser browserID, getenv func(string) string) []string {
	executable := map[browserID]string{
		browserChrome: "chrome.exe",
		browserEdge:   "msedge.exe",
		browserBrave:  "brave.exe",
	}[browser]
	var candidates []string
	for _, root := range []string{
		getenv("ProgramW6432"),
		getenv("ProgramFiles"),
		getenv("ProgramFiles(x86)"),
		getenv("LOCALAPPDATA"),
	} {
		if root == "" {
			continue
		}
		switch browser {
		case browserChrome:
			candidates = append(candidates, filepath.Join(root, "Google", "Chrome", "Application", executable))
		case browserEdge:
			candidates = append(candidates, filepath.Join(root, "Microsoft", "Edge", "Application", executable))
		case browserBrave:
			candidates = append(candidates, filepath.Join(root, "BraveSoftware", "Brave-Browser", "Application", executable))
		}
	}
	candidates = append(candidates, executable)
	return candidates
}

func macBrowserCandidates(browser browserID, getenv func(string) string) []string {
	apps := map[browserID][]string{
		browserChrome: {"Google Chrome.app/Contents/MacOS/Google Chrome"},
		browserEdge:   {"Microsoft Edge.app/Contents/MacOS/Microsoft Edge"},
		browserBrave:  {"Brave Browser.app/Contents/MacOS/Brave Browser"},
	}[browser]
	var candidates []string
	roots := []string{"/Applications"}
	if home := getenv("HOME"); home != "" {
		roots = append(roots, filepath.Join(home, "Applications"))
	}
	for _, root := range roots {
		for _, app := range apps {
			candidates = append(candidates, filepath.Join(root, app))
		}
	}
	return candidates
}

func linuxBrowserCandidates(browser browserID) []string {
	switch browser {
	case browserChrome:
		return []string{"google-chrome", "google-chrome-stable", "/usr/bin/google-chrome", "/usr/bin/google-chrome-stable", "/opt/google/chrome/google-chrome"}
	case browserEdge:
		return []string{"microsoft-edge", "microsoft-edge-stable", "/usr/bin/microsoft-edge", "/usr/bin/microsoft-edge-stable", "/opt/microsoft/msedge/microsoft-edge"}
	case browserBrave:
		return []string{"brave-browser", "brave-browser-stable", "brave", "/usr/bin/brave-browser", "/usr/bin/brave-browser-stable", "/opt/brave.com/brave/brave"}
	default:
		return nil
	}
}
