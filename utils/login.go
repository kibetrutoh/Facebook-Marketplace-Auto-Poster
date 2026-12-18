package utils

import (
	"bufio"
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"os"
	"path/filepath"
	"runtime"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
)

func Login() (*rod.Browser, *rod.Page) {
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}

	accountName := filepath.Base(cwd)
	profileDir := filepath.Join(cwd, "browser_profile")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		panic(err)
	}

	port, err := accountDebugPort(cwd)
	if err != nil {
		panic(err)
	}

	url := "https://web.facebook.com/"

	fmt.Printf("Starting browser - Account: %s, Profile: %s, Port: %d\n", accountName, profileDir, port)

	browserLauncher := launcher.NewUserMode()
	if runtime.GOOS == "windows" {
		chromePath, err := windowsChromePath()
		if err != nil {
			panic(err)
		}
		fmt.Printf("Using Google Chrome: %s\n", chromePath)
		browserLauncher.Bin(chromePath)
	}

	u := browserLauncher.
		Leakless(true).
		NoSandbox(true).
		Headless(false).
		Devtools(false).
		UserDataDir(profileDir).
		Set("remote-debugging-port", fmt.Sprintf("%d", port)).
		Set("disable-notifications").
		MustLaunch()

	browser := rod.New().ControlURL(u).MustConnect().NoDefaultDevice()

	page := browser.MustPage(url).MustWindowMaximize().MustWaitLoad().MustWaitDOMStable()

	fmt.Println("⏳ Initializing Facebook login")

	if page.MustHas(`form input[name="email"]`) && page.MustHas(`form input[name="pass"]`) {
		fmt.Println("Log in to Facebook in the browser, then press ENTER here to continue.")
		if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
			panic(fmt.Errorf("read login confirmation: %w", err))
		}
		page.MustWaitDOMStable()
		fmt.Println("✅ Continuing after login confirmation")
	} else {
		fmt.Println("✅ Facebook login page not detected; continuing")
	}

	return browser, page
}

func windowsChromePath() (string, error) {
	installRoots := []string{
		os.Getenv("ProgramW6432"),
		os.Getenv("ProgramFiles"),
		os.Getenv("ProgramFiles(x86)"),
		os.Getenv("LOCALAPPDATA"),
	}

	for _, root := range installRoots {
		if root == "" {
			continue
		}

		path := filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe")
		info, err := os.Stat(path)
		if err == nil {
			if info.Mode().IsRegular() {
				return path, nil
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("check Google Chrome at %q: %w", path, err)
		}
	}

	return "", fmt.Errorf("Google Chrome not found in standard Windows installation locations")
}

func accountDebugPort(accountPath string) (int, error) {
	const (
		minPort = 9222
		maxPort = 65535
	)

	portRange := maxPort - minPort + 1
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(accountPath))
	start := minPort + int(hash.Sum32()%uint32(portRange))

	for i := range portRange {
		port := minPort + ((start - minPort + i) % portRange)
		if portAvailable(port) {
			return port, nil
		}
	}

	return 0, fmt.Errorf("no available browser debugging ports in range %d-%d", minPort, maxPort)
}

func portAvailable(port int) bool {
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	return listener.Close() == nil
}
