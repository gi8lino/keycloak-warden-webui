package auth

import "github.com/containeroo/appkit/auth/proxy"

// proxyIssuer namespaces trusted-proxy subjects in the local account directory.
const proxyIssuer = "warden-webui-proxy"

// newTrustedProxy validates trusted peers and resolves externally verified administrators.
func newTrustedProxy(cfg proxy.Config, resolve proxy.Resolver[User]) (*proxy.Authenticator[User], error) {
	authenticator, err := proxy.New(cfg, proxyIssuer, resolve)
	if err != nil {
		return nil, err
	}

	return &authenticator, nil
}
