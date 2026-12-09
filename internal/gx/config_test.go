package gx

import "testing"

func TestDefaultConfigUsesPinnedGitHubRelease(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.ZMXVersion != "1.0.2" {
		t.Fatalf("ZMXVersion = %q", cfg.ZMXVersion)
	}
	want := map[Platform]Asset{
		{OS: "linux", Arch: "x86_64"}: {
			URL:          "https://github.com/neurosnap/zmx/releases/download/v1.0.2/zmx-1.0.2-linux-x86_64.tar.gz",
			SHA256:       "2b749b04da1f09a60d08b296b0cb530408f45673bd1e26d6c004b7d96d36f4dd",
			BinarySHA256: "00d12fdda6eff5874687f25c349c5d424f21138002ceaf5bf7018371b50840db",
		},
		{OS: "linux", Arch: "aarch64"}: {
			URL:          "https://github.com/neurosnap/zmx/releases/download/v1.0.2/zmx-1.0.2-linux-aarch64.tar.gz",
			SHA256:       "630c47a1ff93112df5a323e4cee8bfe9abaec0d16501f7f160c33093b914ee7c",
			BinarySHA256: "4c2ca4948bd1b6ce596fea915203bd9156f11e0995158eb2f5d78c1d30be70a6",
		},
		{OS: "macos", Arch: "aarch64"}: {
			URL:          "https://github.com/neurosnap/zmx/releases/download/v1.0.2/zmx-1.0.2-macos-aarch64.tar.gz",
			SHA256:       "340732b4c4251162487e7865af05b29c45b5ebb667647452916f37253c5e6565",
			BinarySHA256: "3406485fcda0f2e4203cd14782881fdc2369ef853d616b865b1279a0dd235c85",
		},
		{OS: "macos", Arch: "x86_64"}: {
			URL:          "https://github.com/neurosnap/zmx/releases/download/v1.0.2/zmx-1.0.2-macos-x86_64.tar.gz",
			SHA256:       "9c892d925f02de960ad29e81a8cd1d0ecab68d81178b7179bf8e8648cac12199",
			BinarySHA256: "d5cdf3aefb3db7f6d6becd78ae7d83267f9b270dfc214483a6944caacc17ccbb",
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
