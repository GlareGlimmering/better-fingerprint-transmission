package upgrade

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"h-ui/model/constant"
	"h-ui/util"
)

func TestPairPreflightRejectsMissingManifestAndIncompatibleCapabilities(t *testing.T) {
	if _, err := preflightReleasePair(context.Background(), releaseInfo{}, "", "", "", Dependencies{}); err == nil {
		t.Fatal("missing pair accepted")
	}
	id := strings.Repeat("a", 40)
	digest := strings.Repeat("b", 64)
	version := os.Getenv("HUI_PAIR_TEST_PANEL_VERSION")
	if version == "" {
		version = "v1.1.0-rc.1"
	}
	p := releasePair{
		Panel:  pairArtifact{version, id, digest},
		Kernel: pairArtifact{"v2.13.0-hui.5", id, digest},
		OS:     "linux", Arch: "amd64", AccountConsistency: 2, AccountBandwidth: 1,
	}
	if err := p.validate(p.Panel.Version); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*releasePair){
		func(p *releasePair) { p.AccountConsistency = 1 },
		func(p *releasePair) { p.AccountBandwidth = 0 },
		func(p *releasePair) { p.Kernel.SHA256 = "" },
		func(p *releasePair) { p.Arch = "arm64" },
		func(p *releasePair) { p.Panel.Version += "-unexpected" },
	} {
		broken := p
		change(&broken)
		if err := broken.validate(p.Panel.Version); err == nil {
			t.Fatal("incompatible pair accepted")
		}
	}
}

func TestPairManifestRecognizesOnlyThePinnedBFTCoreAssetName(t *testing.T) {
	id := strings.Repeat("a", 40)
	digest := strings.Repeat("b", 64)
	p := releasePair{
		Panel:  pairArtifact{"v1.0.1-trc.3", id, digest},
		Kernel: pairArtifact{"v1.3.0-trc.1", id, digest},
		OS:     "linux", Arch: "amd64", AccountConsistency: 2, AccountBandwidth: 1,
		KernelAsset: bftCoreAsset, UpstreamTag: "v2.14.0", UpstreamCommit: id, ACMEDNSWorker: 1, UDPRelay: 1,
	}
	if err := p.validate(p.Panel.Version); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "../" + bftCoreAsset, pairKernelAsset} {
		bad := p
		bad.KernelAsset = name
		if err := bad.validate(p.Panel.Version); err == nil {
			t.Fatalf("accepted unrecognized BFT Core asset %q", name)
		}
	}
}

func TestPairManifestRequiresFixedUDPRelayForMappedEndpoints(t *testing.T) {
	id := strings.Repeat("a", 40)
	digest := strings.Repeat("b", 64)
	p := releasePair{
		Panel:  pairArtifact{"v2.1.1-trc.1", id, digest},
		Kernel: pairArtifact{"v1.4.0-trc.1", id, digest},
		OS:     "linux", Arch: "amd64", AccountConsistency: 2, AccountBandwidth: 1,
		KernelAsset: bftCoreAsset, UpstreamTag: "v2.14.0", UpstreamCommit: id,
		ACMEDNSWorker: 1, UDPRelay: 1, UDPRelayClientAddr: 1,
	}
	if err := p.validate(p.Panel.Version); err != nil {
		t.Fatal(err)
	}
	dns := p
	dns.UDPRelayDNS = 1
	if err := dns.validate(dns.Panel.Version); err != nil {
		t.Fatal(err)
	}
	for _, caps := range [][2]int{{0, 1}, {1, 2}, {1, -1}} {
		bad := dns
		bad.UDPRelayClientAddr, bad.UDPRelayDNS = caps[0], caps[1]
		if bad.validate(bad.Panel.Version) == nil {
			t.Fatalf("accepted mapped and DNS capabilities %v", caps)
		}
	}
	for _, caps := range [][2]int{{0, 1}, {1, 2}, {1, -1}} {
		bad := p
		bad.UDPRelay, bad.UDPRelayClientAddr = caps[0], caps[1]
		if err := bad.validate(p.Panel.Version); err == nil {
			t.Fatalf("accepted fixed and mapped UDP capabilities %v", caps)
		}
	}
}

func TestPairPreflightCompiledArtifacts(t *testing.T) {
	panel, kernel, p := compiledPairFixture(t)
	manifest, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	payload := readPairFixture(t, kernel)
	var corrupt atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest":
			_, _ = w.Write(manifest)
		case "/kernel":
			if corrupt.Load() {
				_, _ = w.Write([]byte("corrupt candidate"))
				return
			}
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	release := releaseInfo{TagName: p.Panel.Version, Assets: []releaseAsset{
		{Name: pairManifestAsset, URL: srv.URL + "/manifest"}, {Name: p.kernelAssetName(), URL: srv.URL + "/kernel"},
	}}
	sums := filepath.Join(t.TempDir(), ChecksumAsset)
	content := fmt.Sprintf("%s  %s\n%s  %s\n%x  %s\n", p.Panel.SHA256, BinaryAsset, p.Kernel.SHA256, p.kernelAssetName(), sha256.Sum256(manifest), pairManifestAsset)
	if err := os.WriteFile(sums, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyCandidate(panel, sums, p.Panel.Version, DefaultDependencies()); err != nil {
		t.Fatal(err)
	}
	if _, err := preflightReleasePair(context.Background(), release, panel, sums, t.TempDir(), DefaultDependencies()); err != nil {
		t.Fatal(err)
	}
	if p.KernelAsset == bftCoreAsset {
		if p.UDPRelayDNS == 1 {
			p.UDPRelayDNS = 0
		} else {
			p.UDPRelayClientAddr ^= 1
		}
		badManifest, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		badDir := t.TempDir()
		badPair := filepath.Join(badDir, pairManifestAsset)
		badSums := filepath.Join(badDir, ChecksumAsset)
		badContent := fmt.Sprintf("%s  %s\n%s  %s\n%x  %s\n", p.Panel.SHA256, BinaryAsset, p.Kernel.SHA256, p.kernelAssetName(), sha256.Sum256(badManifest), pairManifestAsset)
		if err := os.WriteFile(badPair, badManifest, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(badSums, []byte(badContent), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := verifyReleasePairFiles(p.Panel.Version, panel, badSums, badPair, kernel, DefaultDependencies()); err == nil || !strings.Contains(err.Error(), "capabilities do not match") {
			t.Fatalf("mismatched mapped UDP capability result: %v", err)
		}
	}
	corrupt.Store(true)
	if _, err := preflightReleasePair(context.Background(), release, panel, sums, t.TempDir(), DefaultDependencies()); err == nil || !strings.Contains(err.Error(), "SHA256 mismatch") {
		t.Fatalf("corrupt candidate result: %v", err)
	}
}

func compiledPairFixture(t *testing.T) (string, string, releasePair) {
	t.Helper()
	panel, kernel := os.Getenv("HUI_PAIR_TEST_PANEL"), os.Getenv("HUI_PAIR_TEST_KERNEL")
	if panel == "" || kernel == "" {
		t.Skip("requires locally built Linux AMD64 panel and kernel")
	}
	version := os.Getenv("HUI_PAIR_TEST_PANEL_VERSION")
	if version == "" {
		version = "v1.1.0-rc.1"
	}
	if manifest := os.Getenv("HUI_PAIR_TEST_MANIFEST"); manifest != "" {
		p, err := readReleasePair(version, filepath.Join(filepath.Dir(manifest), ChecksumAsset), manifest)
		if err != nil {
			t.Fatal(err)
		}
		return panel, kernel, p
	}
	kernelVersion, _ := constant.ManagedHysteria2Pin()
	return panel, kernel, releasePair{
		Panel:  pairArtifact{version, os.Getenv("HUI_PAIR_TEST_PANEL_COMMIT"), fmt.Sprintf("%x", sha256.Sum256(readPairFixture(t, panel)))},
		Kernel: pairArtifact{kernelVersion, os.Getenv("HUI_PAIR_TEST_KERNEL_COMMIT"), fmt.Sprintf("%x", sha256.Sum256(readPairFixture(t, kernel)))},
		OS:     "linux", Arch: "amd64", AccountConsistency: 2, AccountBandwidth: 1,
	}
}

func readPairFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPairPreflightCompiledArtifactsUpgradesWithMatchingInstalledKernel(t *testing.T) {
	panel, kernel, pair := compiledPairFixture(t)
	manifest, err := json.Marshal(pair)
	if err != nil {
		t.Fatal(err)
	}
	health := healthyPanel(t, func() int { return http.StatusOK })
	f := newUpgradeFixture(t, health.URL)
	f.opts.Version = pair.Panel.Version
	f.opts.Prerelease = false // explicit version works with the default channel
	if strings.HasPrefix(pair.Panel.Version, "v1.") && compareReleaseTags(pair.Panel.Version, "v1.0.0") > 0 {
		f.opts.CurrentVersion = "v1.0.0"
		f.opts.RequirePair = true
	} else if pair.Panel.Version == "v1.0.0" {
		f.opts.CurrentVersion = "v1.0.0-rc.1"
		f.opts.RequirePair = true
	} else if strings.HasPrefix(pair.Panel.Version, "v2.0.2-") {
		f.opts.CurrentVersion = "v2.0.1"
	} else if pair.Panel.Version == "v2.0.1" {
		f.opts.CurrentVersion = "v2.0.1-rc.1"
	} else if usesPairedStableLine(pair.Panel.Version) {
		f.opts.CurrentVersion = "v1.1.0-rc.7"
	}
	installedKernel := filepath.Join(f.opts.DataDir, util.GetHysteria2BinPath())
	if err := os.MkdirAll(filepath.Dir(installedKernel), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(installedKernel, []byte("different kernel"), 0755); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	f.opts.APIBase = server.URL
	mux.HandleFunc("/repos/"+DefaultRepository+"/releases/tags/"+pair.Panel.Version, func(w http.ResponseWriter, r *http.Request) {
		release := releaseInfo{TagName: pair.Panel.Version, Prerelease: isPrereleaseTag(pair.Panel.Version)}
		for _, asset := range []string{BinaryAsset, ChecksumAsset, pairManifestAsset, pair.kernelAssetName()} {
			release.Assets = append(release.Assets, releaseAsset{Name: asset, URL: server.URL + "/" + asset})
		}
		if err := json.NewEncoder(w).Encode(release); err != nil {
			t.Error(err)
		}
	})
	mux.HandleFunc("/"+BinaryAsset, func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, panel) })
	mux.HandleFunc("/"+pair.kernelAssetName(), func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, kernel) })
	mux.HandleFunc("/"+pairManifestAsset, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(manifest) })
	mux.HandleFunc("/"+ChecksumAsset, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%s  %s\n%s  %s\n%x  %s\n", pair.Panel.SHA256, BinaryAsset, pair.Kernel.SHA256, pair.kernelAssetName(), sha256.Sum256(manifest), pairManifestAsset)
	})
	systemctl := f.deps.Command
	f.deps.Command = func(name string, args ...string) ([]byte, error) {
		if name == "systemctl" {
			return systemctl(name, args...)
		}
		return DefaultDependencies().Command(name, args...)
	}
	binary := filepath.Join(f.opts.InstallDir, "h-ui")
	err = Run(context.Background(), f.opts, f.deps)
	if err == nil || (!strings.Contains(err.Error(), "installed HY2 kernel does not match") &&
		!strings.Contains(err.Error(), "identify source pair before maintenance upgrade")) ||
		len(f.commands) != 0 || string(readPairFixture(t, binary)) != "old-binary" {
		t.Fatalf("mismatch must be rejected before systemd or activation, got %v (%v)", err, f.commands)
	}
	if err := copyFile(kernel, installedKernel, 0755); err != nil {
		t.Fatal(err)
	}
	original, err := os.Stat(installedKernel)
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), f.opts, f.deps); err != nil {
		t.Fatal(err)
	}
	if err := verifyFileDigest(binary, pair.Panel.SHA256); err != nil {
		t.Fatal(err)
	}
	current, err := os.Stat(installedKernel)
	if err != nil || !os.SameFile(original, current) {
		t.Fatalf("installed HY2 kernel was replaced: %v", err)
	}
	if err := verifyFileDigest(installedKernel, pair.Kernel.SHA256); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(f.commands, "\n"), "systemctl start h-ui.service") {
		t.Fatalf("panel was not started: %v", f.commands)
	}
}
