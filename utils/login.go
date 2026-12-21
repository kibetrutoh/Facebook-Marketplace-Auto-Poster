package utils

import (
	"bufio"
	"fmt"
	"hash/fnv"
	"net"
	"os"
	"path/filepath"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
)

func Login() (*rod.Browser, *rod.Page) {
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}

	accountName := filepath.Base(cwd)
	browserName, browserPath, err := selectBrowser()
	if err != nil {
		panic(err)
	}
	profileDir := browserProfileDir(cwd, browserName)
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		panic(err)
	}

	port, err := accountDebugPort(profileDir)
	if err != nil {
		panic(err)
	}

	url := "https://web.facebook.com/"

	fmt.Printf("Starting browser - Account: %s, Browser: %s, Profile: %s, Port: %d\n", accountName, browserName, profileDir, port)

	browserLauncher := launcher.NewUserMode()
	if browserPath == "" {
		fmt.Println("Using Rod-managed Chromium; Rod will download it if needed")
	} else {
		fmt.Printf("Using %s: %s\n", browserName, browserPath)
	}

	u := browserLauncher.
		Bin(browserPath).
		Leakless(true).
		NoSandbox(true).
		Headless(false).
		Devtools(false).
		UserDataDir(profileDir).
		Set("remote-debugging-port", fmt.Sprintf("%d", port)).
		Set("disable-notifications").
		MustLaunch()

	browser := rod.New().ControlURL(u).MustConnect().NoDefaultDevice()

	page := browser.MustPage("about:blank").MustWindowMaximize()
	if err := navigateWithReconnect(page, url); err != nil {
		panic(fmt.Errorf("navigate to Facebook login: %w", err))
	}
	page.MustWaitDOMStable()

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
