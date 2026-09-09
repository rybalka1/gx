package gx

import "testing"

func TestDefaultConfigUsesPinnedGitHubRelease(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.ZMXVersion != "0.8.1" {
		t.Fatalf("ZMXVersion = %q", cfg.ZMXVersion)
	}
	want := map[Platform]Asset{
		{OS: "linux", Arch: "x86_64"}: {
			URL:          "https://github.com/neurosnap/zmx/releases/download/v0.8.1/zmx-0.8.1-linux-x86_64.tar.gz",
			SHA256:       "dfd75720b942466f28870731cc86dbc07afa72fb8f3bd5eeb4ff707e4eecebe8",
			BinarySHA256: "48839299cb8bd0aaf1038219541290db19442f354c8fc3cd86ffc28f8aa33816",
		},
		{OS: "linux", Arch: "aarch64"}: {
			URL:          "https://github.com/neurosnap/zmx/releases/download/v0.8.1/zmx-0.8.1-linux-aarch64.tar.gz",
			SHA256:       "943eb44c812333fd450da12097521afd3339436e86f8c2ac618b905c4c9ece68",
			BinarySHA256: "0de28222d03c815e7bac7006ae2cd2e9f6a45351ce3213e6d537908eb9250fc3",
		},
		{OS: "macos", Arch: "aarch64"}: {
			URL:          "https://github.com/neurosnap/zmx/releases/download/v0.8.1/zmx-0.8.1-macos-aarch64.tar.gz",
			SHA256:       "1d86b1c9fba47fa707a6f0e976b20510b07c1c26d0ed010b9414b2a2c5e6beef",
			BinarySHA256: "8734bb8d9c868310ae928088101aceaee868593731a11e1fc5a46d4af42d6112",
		},
		{OS: "macos", Arch: "x86_64"}: {
			URL:          "https://github.com/neurosnap/zmx/releases/download/v0.8.1/zmx-0.8.1-macos-x86_64.tar.gz",
			SHA256:       "3208578ad91d8a62077772dc8a1369a92033d9e84169bac673ef8542b6ff9707",
			BinarySHA256: "9a2421360544954657e742bb5e96eae0bf45c84917fa341c95a08aa1965f133a",
		},
	}
	if len(cfg.Assets) != len(want) {
		t.Fatalf("asset count = %d, want %d", len(cfg.Assets), len(want))
	}
	for platform, asset := range want {
		got, ok := cfg.Assets[platform]
		if !ok {
			t.Errorf("missing asset for %#v", platform)
			continue
		}
		if got != asset {
			t.Errorf("asset for %#v = %+v, want %+v", platform, got, asset)
		}
	}
}
