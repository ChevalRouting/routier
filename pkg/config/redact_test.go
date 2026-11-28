package config

import "testing"

func TestRedactedStripsSecrets(t *testing.T) {
	cfg := &Config{
		Hostname: "edge",
		Friends:  []*Friend{{Name: "b", Token: "tok"}},
		Users:    map[string]*User{"admin": {PasswordHash: "$6$hash"}},
		VPN: VPNConfig{Wireguard: map[string]*Wireguard{"wg0": {
			PrivateKey: "priv",
			Peers:      []WGPeer{{PublicKey: "pub", PresharedKey: "psk"}},
		}}},
		HA: &HA{VRRP: []*VRRPInstance{{ID: 1, Interface: "lan", Password: "vrrp"}}},
	}

	out, err := Redacted(cfg)
	if err != nil {
		t.Fatal(err)
	}

	wg := out.VPN.Wireguard["wg0"]
	if out.Friends[0].Token != "" || out.Users["admin"].PasswordHash != "" || wg.PrivateKey != "" || wg.Peers[0].PresharedKey != "" {
		t.Fatalf("secrets left in redacted config: %+v", out)
	}

	if wg.Peers[0].PublicKey != "pub" || out.Hostname != "edge" || out.HA.VRRP[0].Password != "vrrp" {
		t.Fatalf("non-secret fields lost: %+v", out)
	}

	if cfg.Friends[0].Token != "tok" || cfg.VPN.Wireguard["wg0"].PrivateKey != "priv" {
		t.Fatal("source config was modified")
	}
}

func TestIsSecretName(t *testing.T) {
	secret := []string{"private_key", "preshared_key", "psk", "password", "password_hash", "secret", "token", "api_token", "auth_key", "eab_key", "key", "Authorization"}
	for _, name := range secret {
		if !IsSecretName(name) {
			t.Errorf("%s should be a secret name", name)
		}
	}

	public := []string{"public_key", "identity_public_key", "pubkey_auth", "key_file", "private_key_file", "auth_key_id", "hostname", "name"}
	for _, name := range public {
		if IsSecretName(name) {
			t.Errorf("%s should not be a secret name", name)
		}
	}
}

func TestRedactJSONAtAnyDepth(t *testing.T) {
	in := `{"wg0":{"private_key":"priv","listen_port":51820,"peers":[{"public_key":"pub","preshared_key":"psk"}]},"zones":[{"transfer_key":{"name":"xfr","secret":"tsig"}}],"empty_token":"","headers":{"Authorization":"Bearer x"},"ssh_keys":["ssh-ed25519 AAAA"]}`
	out, err := RedactJSON([]byte(in))
	if err != nil {
		t.Fatal(err)
	}

	want := `{"empty_token":"","headers":{"Authorization":"REDACTED"},"ssh_keys":["ssh-ed25519 AAAA"],"wg0":{"listen_port":51820,"peers":[{"preshared_key":"REDACTED","public_key":"pub"}],"private_key":"REDACTED"},"zones":[{"transfer_key":{"name":"xfr","secret":"REDACTED"}}]}`
	if string(out) != want {
		t.Fatalf("RedactJSON =\n%s\nwant\n%s", out, want)
	}
}

func TestReaderRedactedStripsEverySecret(t *testing.T) {
	cfg := &Config{
		Hostname: "edge",
		Friends:  []*Friend{{Name: "b", Token: "tok"}},
		VPN: VPNConfig{Wireguard: map[string]*Wireguard{"wg0": {
			PrivateKey: "priv",
			Peers:      []WGPeer{{PublicKey: "pub", PresharedKey: "psk"}},
		}}},
		HA: &HA{VRRP: []*VRRPInstance{{ID: 1, Interface: "lan", Password: "vrrp"}}},
	}

	out, err := ReaderRedacted(cfg)
	if err != nil {
		t.Fatal(err)
	}

	wg := out.VPN.Wireguard["wg0"]
	if out.Friends[0].Token != RedactedValue || wg.PrivateKey != RedactedValue || wg.Peers[0].PresharedKey != RedactedValue || out.HA.VRRP[0].Password != RedactedValue {
		t.Fatalf("secrets left in reader config: %+v", out)
	}

	if wg.Peers[0].PublicKey != "pub" || out.Hostname != "edge" {
		t.Fatalf("non-secret fields lost: %+v", out)
	}

	if cfg.VPN.Wireguard["wg0"].PrivateKey != "priv" {
		t.Fatal("source config was modified")
	}
}
