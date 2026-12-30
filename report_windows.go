package main

import (
	"fmt"

	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

func reportVersions() (string, string) {
	v := windows.RtlGetVersion()
	web, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || !reportVersion.MatchString(web) {
		web = "unbekannt"
	}
	return fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber), web
}
