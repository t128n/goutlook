package constants

import "goutlook/internal/msoutlook/config"

const Version = "0.3.1"

const OutlookURL = "https://outlook.cloud.microsoft/mail/"

var OutlookHosts = []string{
	"outlook.cloud.microsoft",
	"outlook.office.com",
	"outlook.office365.com",
	"login.microsoftonline.com",
	"login.live.com",
}

const DefaultClientID = "5e3ce6c0-2b1f-4285-8d4b-75ee78787346"

type scopes struct {
	Graph          string
	Substrate      string
	OutlookService string
}

var SCOPES = scopes{
	Graph:          "https://graph.microsoft.com/.default offline_access",
	Substrate:      "https://substrate.office.com/.default offline_access",
	OutlookService: "https://outlook.office.com/.default offline_access",
}

const CredentialSalt = "outlook-mcp-credential-salt-v1"

// GetConfigDir returns the resolved state directory (historically named config dir).
func GetConfigDir(env map[string]string, platform string) string {
	return config.ResolveAppPaths(env, platform).StateDir
}

func DefaultConfigDir() string {
	return config.DefaultPaths().StateDir
}

const (
	LoginTimeoutMs          = 5 * 60 * 1000
	TokenRefreshThresholdMs = 5 * 60 * 1000
	OverlayStepPauseMs      = 500
	OverlayCompletePauseMs  = 1500
)
