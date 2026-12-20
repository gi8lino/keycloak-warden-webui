package bootstrap

import (
	"testing"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/proxy"
	appkitconfig "github.com/containeroo/appkit/config"
	"github.com/containeroo/tinyflags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gi8lino/warden-webui/internal/cli"
)

func TestAuthenticationConfig(t *testing.T) {
	t.Parallel()

	t.Run("local mode does not require proxy configuration", func(t *testing.T) {
		t.Parallel()

		cfg, err := authenticationConfig(cli.Flags{
			Authentication: appkitconfig.Authentication{Mode: appkitauth.ModeLocal},
			SetupToken:     tinyflags.NewSecret("bootstrap"),
		})
		require.NoError(t, err)
		assert.Equal(t, appkitauth.ModeLocal, cfg.Mode)
		assert.Equal(t, "bootstrap", cfg.SetupToken)
	})

	t.Run("proxy mode preserves explicit header overrides", func(t *testing.T) {
		t.Parallel()

		flags, err := cli.Parse([]string{
			"--auth-mode=proxy",
			"--allow-user-registration=true",
			"--admin-groups=warden-admins,platform-admins",
			"--trusted-proxy-cidrs=127.0.0.1/32",
			"--trusted-username-headers=X-Verified-User",
			"--trusted-group-headers=X-Verified-Groups",
		}, "test")
		require.NoError(t, err)

		cfg, err := authenticationConfig(flags)
		require.NoError(t, err)
		assert.Equal(t, []string{"127.0.0.1/32"}, cfg.Proxy.TrustedCIDRs)
		assert.Equal(t, []string{"X-Verified-User"}, cfg.Proxy.UsernameHeaders)
		assert.Equal(t, []string{"X-Verified-Groups"}, cfg.Proxy.GroupHeaders)
		assert.Equal(t, []string{"warden-admins", "platform-admins"}, cfg.AdminGroups)
		assert.Equal(t, proxy.Defaults().EmailHeaders, cfg.Proxy.EmailHeaders)
		assert.True(t, cfg.AllowUserRegistration)
	})

	t.Run("proxy mode rejects missing trust boundary", func(t *testing.T) {
		t.Parallel()

		flags := cli.Flags{
			Authentication: appkitconfig.Authentication{Mode: appkitauth.ModeProxy},
		}

		_, err := authenticationConfig(flags)

		require.Error(t, err)
	})
}
