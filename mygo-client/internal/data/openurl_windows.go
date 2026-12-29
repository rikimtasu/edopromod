//go:build windows

package data

import (
	"fmt"
	"net/url"
	"os/exec"
	"strings"
)

// OpenExternalURL opens a validated http/https URL in the user's default web browser.
func OpenExternalURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("invalid external URL: %q", rawURL)
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", u.String())
	ConfigureHiddenCmd(cmd)
	return cmd.Start()
}
