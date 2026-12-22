// Package cli parses Warden Web UI deployment flags and environment variables.
package cli

import (
	"net"
	"time"

	appkitconfig "github.com/containeroo/appkit/config"
	"github.com/containeroo/tinyflags"
	"github.com/gi8lino/keycloak-warden/pkg/client"
)

const (
	// defaultApplicationPort serves the browser interface.
	defaultApplicationPort = 8082
	// defaultManagementPort serves probes and metrics.
	defaultManagementPort = 8083
	// defaultSessionLifetime limits browser sessions.
	defaultSessionLifetime = 12 * time.Hour
)

const (
	// sectionWarden groups upstream Warden API connection settings.
	sectionWarden = "Warden API"
	// sectionSetup groups first-administrator bootstrap settings.
	sectionSetup = "Initial setup"
	// sectionAppearance groups theme catalog configuration.
	sectionAppearance = "Appearance"
)

// Flags holds the deployment configuration for both listeners and browser authentication.
type Flags struct {
	// Server contains the application and management listeners, route prefix and public URL.
	Server appkitconfig.Server
	// Authentication contains the selected mode and session lifetime.
	Authentication appkitconfig.Authentication
	// Proxy contains trusted peer and identity header settings.
	Proxy appkitconfig.Proxy
	// OIDC contains the identity provider and browser-flow settings.
	OIDC appkitconfig.OIDC
	// Logging contains diagnostic and access logging settings.
	Logging appkitconfig.Logging
	// WardenURL is the private administrative API base URL.
	WardenURL string
	// WardenToken is the server-only Warden administrator bearer token.
	WardenToken tinyflags.Secret
	// AllowInsecureWardenHTTP permits non-loopback HTTP for trusted upstream connections.
	AllowInsecureWardenHTTP bool
	// WardenRequestTimeout bounds ordinary administrative HTTP requests.
	WardenRequestTimeout time.Duration
	// WardenMaintenanceTimeout bounds maintenance requests independently.
	WardenMaintenanceTimeout time.Duration
	// WardenMaxResponseBytes limits successful administrative response bodies.
	WardenMaxResponseBytes int
	// Database is the private SQLite database for Web UI accounts and sessions.
	Database string
	// ThemeDirectory overlays embedded palettes with deployment-specific YAML files.
	ThemeDirectory string
	// SetupToken authorizes creation of the initial local administrator.
	SetupToken tinyflags.Secret
	// AdminGroups restricts external administrator access to any matching group; empty disables the group gate.
	AdminGroups []string
	// Overrides describes values explicitly supplied by flags or environment variables.
	Overrides tinyflags.Overrides
}

// Parse registers Appkit's shared flags alongside Warden Web UI's own settings.
func Parse(args []string, version string) (flags Flags, err error) {
	tf := appkitconfig.NewFlagSet("warden-webui", "WARDEN_WEBUI", version)
	tf.SectionOrder(
		appkitconfig.SectionServer,
		sectionWarden,
		appkitconfig.SectionDatabase,
		sectionSetup,
		appkitconfig.SectionAuthentication,
		appkitconfig.SectionProxy,
		appkitconfig.SectionOIDC,
		sectionAppearance,
		appkitconfig.SectionLogging,
	)

	tf.NoPositional()

	localhost := net.IPv4(127, 0, 0, 1)
	finalizeServer := appkitconfig.RegisterServer(tf, &flags.Server, appkitconfig.ServerOptions{
		ListenAddress: &net.TCPAddr{
			IP:   localhost,
			Port: defaultApplicationPort,
		},
		ManagementListenAddress: &net.TCPAddr{
			IP:   localhost,
			Port: defaultManagementPort,
		},
		PublicURL: "http://127.0.0.1:8082",
	})

	finalizeAuthentication := RegisterAuthentication(tf, &flags)
	finalizeLogging := appkitconfig.RegisterLogging(tf, &flags.Logging)

	registerWardenFlags(tf, &flags)
	registerLocalFlags(tf, &flags)

	tf.StringVar(&flags.ThemeDirectory, "theme-directory", "", "Directory containing custom theme YAML files").
		Section(sectionAppearance)

	if err := tf.Parse(args); err != nil {
		return Flags{}, err
	}

	finalizeServer()
	finalizeAuthentication()
	finalizeLogging()

	// An explicitly empty group flag is parsed as a single empty string.
	if len(flags.AdminGroups) == 1 && flags.AdminGroups[0] == "" {
		flags.AdminGroups = nil
	}

	flags.Overrides = tf.Overrides()

	return flags, nil
}

// RegisterAuthentication registers browser authentication flags.
func RegisterAuthentication(tf *tinyflags.FlagSet, cfg *Flags) func() {
	finalizeAuthentication := appkitconfig.RegisterAuthentication(tf, &cfg.Authentication, appkitconfig.AuthenticationOptions{
		RegisterSessionLifetime: true,
		DefaultSessionLifetime:  defaultSessionLifetime,
	})

	appkitconfig.RegisterProxy(tf, &cfg.Proxy)
	appkitconfig.RegisterOIDC(tf, &cfg.OIDC)

	tf.StringSliceVar(&cfg.AdminGroups, "admin-groups", nil, "External administrator groups (any match; empty permits all verified identities)").
		Section(appkitconfig.SectionAuthentication).
		Placeholder("GROUP...").
		AllowEmpty().
		FinalizeAll(func(values []string) ([]string, error) {
			if len(values) == 1 && values[0] == "" {
				return nil, nil
			}

			return values, nil
		}).
		Value()

	return finalizeAuthentication
}

// registerWardenFlags configures access to the Warden administration API.
func registerWardenFlags(tf *tinyflags.FlagSet, cfg *Flags) {
	tf.StringVar(&cfg.WardenURL, "warden-url", "http://127.0.0.1:8080", "Warden application API URL").
		Section(sectionWarden).
		NotBlank()

	tf.SecretVar(&cfg.WardenToken, "warden-admin-token", tinyflags.Secret{}, "Bearer token matching Warden's admin token (generate on Warden with openssl rand -hex 32)").
		Section(sectionWarden)

	tf.BoolVar(&cfg.AllowInsecureWardenHTTP, "allow-insecure-warden-http", false,
		"Allow unencrypted HTTP to a non-loopback Warden URL (admin token is sent in cleartext)").
		Section(sectionWarden).
		Strict()

	tf.DurationVar(&cfg.WardenRequestTimeout, "warden-request-timeout", client.DefaultRequestTimeout,
		"Timeout for ordinary Warden administrative requests").
		Section(sectionWarden).
		Validate(tinyflags.Positive[time.Duration]())

	tf.DurationVar(&cfg.WardenMaintenanceTimeout, "warden-maintenance-timeout", client.DefaultMaintenanceTimeout,
		"Timeout for Warden maintenance requests").
		Section(sectionWarden).
		Validate(tinyflags.Positive[time.Duration]())

	tf.IntVar(&cfg.WardenMaxResponseBytes, "warden-max-response-bytes", client.DefaultMaxResponseBytes,
		"Maximum successful Warden administrative response size in bytes").
		Section(sectionWarden).
		Validate(client.ValidateMaxResponseBytes)
}

// registerLocalFlags configures the private credential database and first-run bootstrap secret.
func registerLocalFlags(tf *tinyflags.FlagSet, cfg *Flags) {
	tf.StringVar(&cfg.Database, "database", "warden-webui.db", "Private Web UI SQLite database path").
		Section(appkitconfig.SectionDatabase).
		NotBlank()

	tf.SecretVar(&cfg.SetupToken, "setup-token", tinyflags.Secret{}, "One-time setup token (at least 32 bytes until initial setup is complete; generate with openssl rand -hex 32)").
		Section(sectionSetup)
}
