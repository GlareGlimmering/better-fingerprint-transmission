package upgrade

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/glebarez/go-sqlite"
	"h-ui/deploy"
	"h-ui/model/constant"
	"h-ui/util"
)

const (
	DefaultRepository   = "GlareGlimmering/better-fingerprint-transmission"
	BinaryAsset         = "h-ui-linux-amd64"
	ChecksumAsset       = "SHA256SUMS"
	DefaultPanelPort    = constant.PanelPort
	DefaultUnitPath     = "/etc/systemd/system/h-ui.service"
	panelHealthAttempts = 60
	panelHealthInterval = time.Second
)

// Stable, regular RC, legacy custom, and test RC tags are installable.
var releaseTagPattern = regexp.MustCompile(`^v(?:(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-custom\.(0|[1-9]\d*)(?:-rc\.(0|[1-9]\d*))?|-rc\.(0|[1-9]\d*))?|(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)-trc\.(0|[1-9]\d*))$`)
var scriptPattern = regexp.MustCompile(`<script[^>]+src=["']([^"']+)["']`)

type Options struct {
	SystemdWorker   bool
	jobDir          string
	Version         string
	Prerelease      bool
	RequirePair     bool
	Yes             bool
	CurrentVersion  string
	Repository      string
	APIBase         string
	InstallDir      string
	DataDir         string
	StateDir        string
	ServiceName     string
	SystemdUnitPath string
	CLILinkPath     string
	HealthURL       string
	BackupLimit     int
	Input           io.Reader
	Output          io.Writer
}

type Dependencies struct {
	GOOS           string
	GOARCH         string
	EUID           int
	HTTPClient     *http.Client
	Command        func(string, ...string) ([]byte, error)
	BackupDatabase func(string, string) error
	Now            func() time.Time
	Sleep          func(time.Duration)
}

type releaseInfo struct {
	TagName    string         `json:"tag_name"`
	Prerelease bool           `json:"prerelease"`
	Draft      bool           `json:"draft"`
	Assets     []releaseAsset `json:"assets"`
}

type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type snapshot struct {
	ExitActive *bool
	Dir        string
	Files      map[string]string
	Metadata   map[string]fileMetadata
	Absent     []string
}

type snapshotManifest struct {
	ExitActive *bool                   `json:"localExitActive,omitempty"`
	Files      map[string]string       `json:"files"`
	Metadata   map[string]fileMetadata `json:"metadata"`
	Absent     []string                `json:"absent"`
}

type fileMetadata struct {
	Mode uint32 `json:"mode"`
	UID  int    `json:"uid"`
	GID  int    `json:"gid"`
}

func DefaultOptions() Options {
	return Options{
		Version: "latest", Repository: DefaultRepository,
		APIBase:    "https://api.github.com",
		InstallDir: "/usr/local/h-ui", DataDir: "/usr/local/h-ui",
		StateDir: "/var/lib/h-ui", ServiceName: "h-ui.service", SystemdUnitPath: DefaultUnitPath,
		BackupLimit: 5, Input: os.Stdin, Output: os.Stdout,
	}
}

func DefaultDependencies() Dependencies {
	return Dependencies{
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, EUID: currentEUID(),
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
		Command: func(name string, args ...string) ([]byte, error) {
			return exec.Command(name, args...).CombinedOutput()
		},
		BackupDatabase: backupSQLiteDatabase,
		Now:            time.Now,
		Sleep:          time.Sleep,
	}
}

func Run(ctx context.Context, opts Options, deps Dependencies) error {
	if err := normalizeAndValidate(&opts, &deps); err != nil {
		return err
	}
	current, ok := releaseTagParts(opts.CurrentVersion)
	if !ok {
		return errors.New("cannot determine the installed release version; upgrade refused")
	}
	if opts.Version != "latest" {
		if err := requireSupportedMajor(current[0], opts.Version); err != nil {
			return err
		}
	}
	release, err := resolveRelease(ctx, opts, deps)
	if err != nil {
		return fmt.Errorf("resolve target release: %w", err)
	}
	if !releaseTagPattern.MatchString(release.TagName) {
		return fmt.Errorf("release tag %q is not an allowed h-ui version", release.TagName)
	}
	if opts.Version == "latest" {
		isRCTag := strings.Contains(release.TagName, "-rc.")
		if !opts.Prerelease && (release.Prerelease || isPrereleaseTag(release.TagName)) {
			return errors.New("stable channel returned a prerelease; refusing upgrade")
		}
		if opts.Prerelease && (!release.Prerelease || !isRCTag) {
			return errors.New("prerelease channel returned a stable release; refusing upgrade")
		}
		if releaseTagPattern.MatchString(opts.CurrentVersion) && compareReleaseTags(release.TagName, opts.CurrentVersion) < 0 {
			return fmt.Errorf("no upgrade available: current %s is newer than automatic channel target %s; refusing automatic downgrade", opts.CurrentVersion, release.TagName)
		}
	}
	if opts.Version != "latest" && isPrereleaseTag(opts.CurrentVersion) &&
		releaseTagPattern.MatchString(opts.CurrentVersion) && !release.Prerelease &&
		!isPrereleaseTag(release.TagName) && compareReleaseTags(release.TagName, opts.CurrentVersion) < 0 {
		return errors.New("refusing prerelease-to-stable downgrade; restore the matching pre-upgrade snapshot")
	}
	if err := requireSupportedMajor(current[0], release.TagName); err != nil {
		return err
	}
	if opts.CurrentVersion == release.TagName {
		fmt.Fprintf(opts.Output, "BFT is already at %s\n", release.TagName)
		return installBFTCommand(opts)
	}

	workDir, err := os.MkdirTemp(opts.InstallDir, ".upgrade-download-*")
	if err != nil {
		return fmt.Errorf("create upgrade staging directory: %w", err)
	}
	handedOff := false
	defer func() {
		if !handedOff {
			os.RemoveAll(workDir)
		}
	}()
	candidate := filepath.Join(workDir, BinaryAsset)
	checksumPath := filepath.Join(workDir, ChecksumAsset)
	if err := downloadReleaseAssets(ctx, release, candidate, checksumPath, deps); err != nil {
		return err
	}
	paired := opts.RequirePair || standardRCTag.MatchString(release.TagName) || usesPairedStableLine(release.TagName)
	if paired {
		if release.Draft || release.Prerelease != isPrereleaseTag(release.TagName) {
			return errors.New("paired release tag and published channel do not match")
		}
		if err := verifyPairExecutable(candidate); err != nil {
			return fmt.Errorf("panel candidate: %w", err)
		}
	}
	if err := verifyCandidate(candidate, checksumPath, release.TagName, deps); err != nil {
		return err
	}

	var kernelDigest string
	var sourcePair *migrationSourcePair
	if paired {
		kernelDigest, err = preflightReleasePair(ctx, release, candidate, checksumPath, workDir, deps)
		if err != nil {
			return fmt.Errorf("paired upgrade preflight: %w", err)
		}
		kernelPath := filepath.Join(opts.DataDir, util.GetHysteria2BinPath())
		if err := verifyFileDigest(kernelPath, kernelDigest); err != nil {
			if !opts.RequirePair && (!usesPairedStableLine(opts.CurrentVersion) || !usesPairedStableLine(release.TagName)) {
				return fmt.Errorf("installed HY2 kernel does not match the target release pair: %w; use the verified migration installer", err)
			}
			source, err := readInstalledPair(ctx, opts, workDir, deps)
			if err != nil {
				return fmt.Errorf("identify source pair before maintenance upgrade: %w", err)
			}
			sourcePair = &source
			fmt.Fprintln(opts.Output, "The target uses a different HY2 kernel; a maintenance window will replace both components.")
		} else {
			fmt.Fprintln(opts.Output, "Installed HY2 kernel matches the target pair; upgrading the panel only.")
		}
	}

	channel := "stable"
	if release.Prerelease {
		channel = "prerelease"
	}
	fmt.Fprintf(opts.Output, "Current: %s\nTarget: %s\nChannel: %s\n", opts.CurrentVersion, release.TagName, channel)
	if !opts.Yes {
		fmt.Fprint(opts.Output, "Continue with the upgrade? [y/N]: ")
		answer, _ := bufio.NewReader(opts.Input).ReadString('\n')
		answer = strings.ToLower(strings.TrimSpace(answer))
		if answer != "y" && answer != "yes" {
			return errors.New("upgrade cancelled")
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	opts.Version = release.TagName
	if opts.SystemdWorker {
		return dispatchActivation(workDir, opts, kernelDigest, sourcePair, deps, &handedOff)
	}
	releaseLock, err := lockUpgrade(opts.InstallDir)
	if err != nil {
		return err
	}
	defer releaseLock()
	return activateVerified(ctx, workDir, opts, kernelDigest, sourcePair, deps)
}

func activateVerified(ctx context.Context, workDir string, opts Options, kernelDigest string, sourcePair *migrationSourcePair, deps Dependencies) error {
	candidate := filepath.Join(workDir, BinaryAsset)
	if sourcePair != nil {
		if err := migratePairLocked(ctx, workDir, opts, deps, *sourcePair, nil); err != nil {
			return err
		}
		pruneBackups(filepath.Join(opts.StateDir, "backups"), opts.BackupLimit)
		if err := installBFTCommand(opts); err != nil {
			return fmt.Errorf("upgraded to %s; finish setting up the CLI: %w", opts.Version, err)
		}
		return nil
	}
	if kernelDigest != "" {
		kernelPath := filepath.Join(opts.DataDir, util.GetHysteria2BinPath())
		if err := verifyFileDigest(kernelPath, kernelDigest); err != nil {
			return fmt.Errorf("installed HY2 kernel changed during upgrade preflight: %w", err)
		}
	}

	active, err := serviceState(opts.ServiceName, deps)
	if err != nil {
		return fmt.Errorf("inspect h-ui service state: %w", err)
	}
	snap, err := createSnapshot(opts, opts.Version, deps)
	if err != nil {
		return fmt.Errorf("create pre-upgrade snapshot: %w", err)
	}
	if err := activateCandidate(candidate, opts.Version, active, snap, opts, deps); err != nil {
		return err
	}
	if err := writeUpgradeRecord(snap.Dir, opts.CurrentVersion, opts.Version, "success", deps.Now()); err != nil {
		return fmt.Errorf("commit upgrade record: %w", err)
	}
	if err := installBFTCommand(opts); err != nil {
		return fmt.Errorf("upgraded to %s; finish setting up the CLI: %w", opts.Version, err)
	}
	pruneBackups(filepath.Join(opts.StateDir, "backups"), opts.BackupLimit)
	if active {
		fmt.Fprintf(opts.Output, "Upgrade successful. Running version: %s\n", opts.Version)
	} else {
		fmt.Fprintf(opts.Output, "Upgrade installed %s; h-ui.service remains stopped because it was stopped before the upgrade.\n", opts.Version)
	}
	return nil
}

func requireSupportedMajor(currentMajor int, target string) error {
	parts, ok := releaseTagParts(target)
	if !ok {
		return fmt.Errorf("invalid target version %q", target)
	}
	if parts[0] < currentMajor {
		return fmt.Errorf("refusing major-version downgrade from v%d to %s; restore the matching pre-upgrade snapshot", currentMajor, target)
	}
	if parts[0] > 3 {
		return fmt.Errorf("target %s is outside the supported upgrade lines", target)
	}
	return nil
}

func normalizeAndValidate(opts *Options, deps *Dependencies) error {
	defaults := DefaultOptions()
	if opts.Version == "" {
		opts.Version = defaults.Version
	}
	if opts.Repository == "" {
		opts.Repository = defaults.Repository
	}
	if opts.APIBase == "" {
		opts.APIBase = defaults.APIBase
	}
	if opts.InstallDir == "" {
		opts.InstallDir = defaults.InstallDir
	}
	if opts.DataDir == "" {
		opts.DataDir = defaults.DataDir
	}
	if opts.StateDir == "" {
		opts.StateDir = defaults.StateDir
	}
	if opts.ServiceName == "" {
		opts.ServiceName = defaults.ServiceName
	}
	if opts.SystemdUnitPath == "" {
		opts.SystemdUnitPath = defaults.SystemdUnitPath
	}
	if opts.CLILinkPath == "" {
		opts.CLILinkPath = filepath.Join(opts.InstallDir, "bft")
		if opts.InstallDir == defaults.InstallDir {
			opts.CLILinkPath = cliLinkPath
		}
	}
	if err := validateCLILink(opts.CLILinkPath, filepath.Join(opts.InstallDir, "h-ui")); err != nil {
		return err
	}
	if opts.BackupLimit == 0 {
		opts.BackupLimit = defaults.BackupLimit
	}
	if opts.Input == nil {
		opts.Input = defaults.Input
	}
	if opts.Output == nil {
		opts.Output = defaults.Output
	}
	if deps.HTTPClient == nil {
		deps.HTTPClient = DefaultDependencies().HTTPClient
	}
	if deps.Command == nil {
		deps.Command = DefaultDependencies().Command
	}
	if deps.BackupDatabase == nil {
		deps.BackupDatabase = backupSQLiteDatabase
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Sleep == nil {
		deps.Sleep = time.Sleep
	}
	if deps.GOOS == "" {
		deps.GOOS = runtime.GOOS
	}
	if deps.GOARCH == "" {
		deps.GOARCH = runtime.GOARCH
	}
	if deps.GOOS != "linux" || deps.GOARCH != "amd64" {
		return fmt.Errorf("unsupported platform %s/%s; D10 supports linux/amd64", deps.GOOS, deps.GOARCH)
	}
	if deps.EUID != 0 {
		return errors.New("bft update must be run as root")
	}
	if opts.Version != "latest" && !releaseTagPattern.MatchString(opts.Version) {
		return fmt.Errorf("invalid target version %q", opts.Version)
	}
	if _, err := os.Stat(filepath.Join(opts.InstallDir, "h-ui")); err != nil {
		return fmt.Errorf("existing h-ui installation not found: %w", err)
	}
	return nil
}

func resolveRelease(ctx context.Context, opts Options, deps Dependencies) (releaseInfo, error) {
	base := strings.TrimRight(opts.APIBase, "/") + "/repos/" + opts.Repository + "/releases"
	if opts.Version != "latest" {
		return fetchRelease(ctx, base+"/tags/"+url.PathEscape(opts.Version), deps)
	}
	// Automatic stable updates stay on the installed major. A v2 to v3
	// transition requires an explicit target and a v3-aware updater.
	currentMajor, _, _ := strings.Cut(opts.CurrentVersion, ".")
	pairedStable := !opts.Prerelease && usesPairedStableLine(opts.CurrentVersion)
	if !opts.Prerelease && !pairedStable {
		return fetchRelease(ctx, base+"/latest", deps)
	}
	query := "?per_page=30"
	if pairedStable {
		query = "?per_page=100"
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+query, nil)
	req.Header.Set("User-Agent", "h-ui-upgrader")
	resp, err := deps.HTTPClient.Do(req)
	if err != nil {
		return releaseInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return releaseInfo{}, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}
	var releases []releaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return releaseInfo{}, err
	}
	var selected *releaseInfo
	for index := range releases {
		release := &releases[index]
		if release.Draft || !releaseTagPattern.MatchString(release.TagName) {
			continue
		}
		if pairedStable {
			if release.Prerelease || !strings.HasPrefix(release.TagName, currentMajor+".") || strings.Contains(release.TagName, "-") {
				continue
			}
		} else if !release.Prerelease || !strings.Contains(release.TagName, "-rc.") {
			continue
		}
		if selected == nil || compareReleaseTags(release.TagName, selected.TagName) > 0 {
			selected = release
		}
	}
	if selected != nil {
		return *selected, nil
	}
	if pairedStable {
		return releaseInfo{}, fmt.Errorf("no published %s stable release found", currentMajor)
	}
	return releaseInfo{}, errors.New("no allowed prerelease found")
}

func compareReleaseTags(left, right string) int {
	leftParts, leftOK := releaseTagParts(left)
	rightParts, rightOK := releaseTagParts(right)
	if !leftOK || !rightOK {
		return strings.Compare(left, right)
	}
	for index := range leftParts {
		if leftParts[index] < rightParts[index] {
			return -1
		}
		if leftParts[index] > rightParts[index] {
			return 1
		}
	}
	return 0
}

func isPrereleaseTag(tag string) bool {
	return strings.Contains(tag, "-rc.") || strings.Contains(tag, "-trc.")
}

func releaseTagParts(tag string) ([6]int, bool) {
	match := releaseTagPattern.FindStringSubmatch(tag)
	if match == nil {
		return [6]int{}, false
	}
	// The release regex validates the full shape; split the numeric fields here
	// so rc.10 is compared numerically rather than lexicographically with rc.9.
	numeric := regexp.MustCompile(`\d+`).FindAllString(tag, -1)
	if len(numeric) < 3 || len(numeric) > 5 {
		return [6]int{}, false
	}
	parts := [6]int{}
	for index, value := range numeric {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return [6]int{}, false
		}
		if index < 4 {
			parts[index] = parsed
		}
	}
	if len(numeric) == 3 {
		parts[3] = int(^uint(0) >> 1) // stable SemVer follows any custom prerelease of the same core
		parts[4] = 1
	} else if len(numeric) == 4 && isPrereleaseTag(tag) {
		parts[5] = parts[3]
		parts[3] = int(^uint(0) >> 1)
		if strings.Contains(tag, "-trc.") {
			parts[4] = -1 // Test RCs precede regular RCs of the same version.
		}
	} else if len(numeric) == 5 {
		parts[4] = 0 // prerelease sorts before the matching stable release
		parts[5], _ = strconv.Atoi(numeric[4])
	} else {
		parts[4] = 1
	}
	return parts, true
}

func fetchRelease(ctx context.Context, endpoint string, deps Dependencies) (releaseInfo, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	req.Header.Set("User-Agent", "h-ui-upgrader")
	resp, err := deps.HTTPClient.Do(req)
	if err != nil {
		return releaseInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return releaseInfo{}, fmt.Errorf("release not found (HTTP %d)", resp.StatusCode)
	}
	var release releaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return releaseInfo{}, err
	}
	if release.Draft {
		return releaseInfo{}, errors.New("draft releases cannot be installed")
	}
	return release, nil
}

func downloadReleaseAssets(ctx context.Context, release releaseInfo, binary, sums string, deps Dependencies) error {
	assets := map[string]string{}
	for _, asset := range release.Assets {
		assets[asset.Name] = asset.URL
	}
	for name, destination := range map[string]string{BinaryAsset: binary, ChecksumAsset: sums} {
		assetURL := assets[name]
		if assetURL == "" {
			return fmt.Errorf("release %s is missing %s", release.TagName, name)
		}
		if err := downloadFile(ctx, assetURL, destination, deps); err != nil {
			return fmt.Errorf("download %s: %w", name, err)
		}
	}
	return nil
}

func downloadFile(ctx context.Context, source, destination string, deps Dependencies) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	req.Header.Set("User-Agent", "h-ui-upgrader")
	resp, err := deps.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(file, resp.Body)
	syncErr := file.Sync()
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func verifyCandidate(candidate, checksumPath, targetVersion string, deps Dependencies) error {
	expected, err := expectedChecksum(checksumPath, BinaryAsset)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(candidate)
	if err != nil {
		return err
	}
	actual := fmt.Sprintf("%x", sha256.Sum256(content))
	if !strings.EqualFold(actual, expected) {
		return fmt.Errorf("SHA-256 mismatch: got %s, expected %s", actual, expected)
	}
	// Permissions are preflight: a missing executable bit must never be found
	// after the production service has already been stopped.
	if err := os.Chmod(candidate, 0755); err != nil {
		return fmt.Errorf("make candidate executable: %w", err)
	}
	output, err := deps.Command(candidate, "version")
	if err != nil {
		return fmt.Errorf("execute candidate version check: %w: %s", err, strings.TrimSpace(string(output)))
	}
	reported := strings.TrimSpace(string(output))
	if reported != targetVersion && reported != "h-ui version "+targetVersion && reported != "BFT version "+targetVersion && reported != "Better HY2 version "+targetVersion {
		return fmt.Errorf("candidate reports %q, expected exact version %s", reported, targetVersion)
	}
	return nil
}

func expectedChecksum(path, asset string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == asset && regexp.MustCompile(`^[a-fA-F0-9]{64}$`).MatchString(fields[0]) {
			return strings.ToLower(fields[0]), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s does not contain a valid checksum for %s", path, asset)
}

// Only include the sibling service if this installation owns its unit.
func snapshotExit(opts Options, deps Dependencies, snap *snapshot) ([]string, error) {
	unit := filepath.Join(filepath.Dir(opts.SystemdUnitPath), deploy.ExitService)
	dir := filepath.Join(filepath.Dir(opts.StateDir), "bft-relay-exit")
	info, err := os.Lstat(unit)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("unexpected local Exit unit type")
	}
	content, err := os.ReadFile(unit)
	if err != nil {
		return nil, err
	}
	if !deploy.ManagedExitUnit(string(content)) {
		return nil, errors.New("cannot snapshot a customized local Exit unit")
	}
	state, err := uninstallServiceState(deploy.ExitService, func(args ...string) (string, error) {
		out, err := deps.Command("systemctl", args...)
		return string(out), err
	})
	if err != nil {
		return nil, err
	}
	if state["FragmentPath"] != unit || state["DropInPaths"] != "" || state["NeedDaemonReload"] != "no" || (state["ActiveState"] != "active" && state["ActiveState"] != "inactive") {
		return nil, errors.New("local Exit unit is overridden, not loaded or changing state")
	}
	active := state["ActiveState"] == "active"
	snap.ExitActive = &active
	info, err = os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, errors.New("missing or redirected local Exit state directory")
	}
	paths := []string{unit}
	for _, name := range []string{"settings.json", "wireguard.key", "peers.json", "bin/wg"} {
		path := filepath.Join(dir, name)
		if err := checkUninstallPath(path, false); err != nil {
			return nil, err
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) && (name == "peers.json" || name == "bin/wg") {
			if name == "peers.json" {
				snap.Absent = append(snap.Absent, path)
			}
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("missing or unsafe local Exit file: %s", path)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func createSnapshot(opts Options, target string, deps Dependencies) (snapshot, error) {
	root := filepath.Join(opts.StateDir, "backups")
	name := "upgrade-" + deps.Now().UTC().Format("20060102T150405.000000000Z") + "-" + strings.TrimPrefix(target, "v")
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return snapshot{}, err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(dir)
		}
	}()
	snap := snapshot{Dir: dir, Files: map[string]string{}, Metadata: map[string]fileMetadata{}}
	paths := []string{
		filepath.Join(opts.InstallDir, "h-ui"),
		filepath.Join(opts.DataDir, util.GetHysteria2BinPath()),
		opts.SystemdUnitPath,
		filepath.Join(opts.DataDir, constant.Hysteria2ConfigPath),
		filepath.Join(opts.StateDir, "xray", "config.json"),
		filepath.Join(opts.StateDir, "xray", "config.previous.json"),
		filepath.Join(opts.StateDir, "xray", "candidate.json"),
		filepath.Join(opts.StateDir, "xray", "certs", "ca.crt"),
		filepath.Join(opts.DataDir, constant.Hysteria2ConfigPath) + ".candidate",
	}
	hy2Config := filepath.Join(opts.DataDir, constant.Hysteria2ConfigPath)
	for _, file := range []string{hy2Config, hy2Config + ".candidate"} {
		if err := util.ProtectPrivateFile(file); err != nil {
			return snapshot{}, fmt.Errorf("protect legacy HY2 configuration: %w", err)
		}
	}
	exitPaths, err := snapshotExit(opts, deps, &snap)
	if err != nil {
		return snapshot{}, err
	}
	paths = append(paths, exitPaths...)
	for index, source := range paths {
		info, err := os.Stat(source)
		if err == nil && !info.IsDir() {
			destination := filepath.Join(dir, fmt.Sprintf("file-%d-%s", index, filepath.Base(source)))
			mode := info.Mode().Perm()
			if filepath.Dir(source) == filepath.Join(filepath.Dir(opts.StateDir), "bft-relay-exit") {
				mode = 0600
			}
			if err := copyFile(source, destination, mode); err != nil {
				return snapshot{}, err
			}
			snap.Files[source] = destination
			uid, gid := fileOwnership(info)
			snap.Metadata[source] = fileMetadata{Mode: uint32(mode), UID: uid, GID: gid}
		} else if os.IsNotExist(err) {
			snap.Absent = append(snap.Absent, source)
		} else if err != nil {
			return snapshot{}, fmt.Errorf("inspect %s: %w", source, err)
		}
	}
	database := filepath.Join(opts.DataDir, "data", "h_ui.db")
	if _, err := os.Stat(database); err == nil {
		destination := filepath.Join(dir, "h_ui.db")
		if err := deps.BackupDatabase(database, destination); err != nil {
			return snapshot{}, fmt.Errorf("backup SQLite database: %w", err)
		}
		if err := util.ProtectPrivateFile(destination); err != nil {
			return snapshot{}, fmt.Errorf("protect SQLite backup: %w", err)
		}
		snap.Files[database] = destination
		if info, infoErr := os.Stat(database); infoErr == nil {
			uid, gid := fileOwnership(info)
			snap.Metadata[database] = fileMetadata{Mode: 0600, UID: uid, GID: gid}
		}
	} else if os.IsNotExist(err) {
		snap.Absent = append(snap.Absent, database)
	} else {
		return snapshot{}, fmt.Errorf("inspect SQLite database: %w", err)
	}
	manifest, err := json.MarshalIndent(snapshotManifest{ExitActive: snap.ExitActive, Files: snap.Files, Metadata: snap.Metadata, Absent: snap.Absent}, "", "  ")
	if err != nil {
		return snapshot{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), manifest, 0640); err != nil {
		return snapshot{}, err
	}
	if err := writeUpgradeRecord(dir, opts.CurrentVersion, target, "prepared", deps.Now()); err != nil {
		return snapshot{}, err
	}
	complete = true
	return snap, nil
}

func activateCandidate(candidate, target string, wasActive bool, snap snapshot, opts Options, deps Dependencies) error {
	binary := filepath.Join(opts.InstallDir, "h-ui")
	previous := filepath.Join(opts.InstallDir, ".h-ui-upgrade-previous")
	if err := armRecovery(opts, snap, wasActive); err != nil {
		return err
	}
	_ = os.Remove(previous)
	if wasActive {
		if output, err := deps.Command("systemctl", "stop", opts.ServiceName); err != nil {
			return fmt.Errorf("stop current h-ui: %w: %s", err, strings.TrimSpace(string(output)))
		}
	}
	if opts.jobDir != "" {
		if wasActive {
			if err := migrationRequireStopped(opts, deps); err != nil {
				return err
			}
			if err := refreshStoppedDB(filepath.Join(opts.DataDir, constant.SqliteDBPath), snap, deps); err != nil {
				return err
			}
		}
		if err := writeUpgradeRecord(snap.Dir, opts.CurrentVersion, target, "activating-panel", deps.Now()); err != nil {
			return err
		}
	}
	if err := os.Rename(binary, previous); err != nil {
		if wasActive {
			if restoreErr := restartAndVerifyPrevious(opts, deps); restoreErr != nil {
				return fmt.Errorf("preserve current binary: %v; CRITICAL: restart unchanged service failed: %w", err, restoreErr)
			}
		}
		return fmt.Errorf("preserve current binary: %w", err)
	}
	if err := os.Rename(candidate, binary); err != nil {
		if restoreErr := os.Rename(previous, binary); restoreErr != nil {
			return fmt.Errorf("activate new binary: %v; CRITICAL: restore previous binary failed: %w", err, restoreErr)
		}
		if wasActive {
			if restoreErr := restartAndVerifyPrevious(opts, deps); restoreErr != nil {
				return fmt.Errorf("activate new binary: %v; CRITICAL: restart previous service failed: %w", err, restoreErr)
			}
		}
		return fmt.Errorf("activate new binary: %w", err)
	}

	var startOutput []byte
	var startErr error
	if err := writeSystemdUnit(opts); err != nil {
		startErr = fmt.Errorf("write standard systemd unit: %w", err)
	}
	if startErr == nil {
		if output, err := deps.Command("systemctl", "daemon-reload"); err != nil {
			startErr = fmt.Errorf("reload systemd unit: %w: %s", err, strings.TrimSpace(string(output)))
		}
	}
	if startErr == nil && wasActive {
		startOutput, startErr = deps.Command("systemctl", "start", opts.ServiceName)
		if startErr == nil && !serviceActive(opts.ServiceName, deps) {
			startErr = errors.New("systemd did not report the service active")
		}
		if startErr == nil {
			startErr = waitForHealthyPanel(opts, deps)
		}
	}
	if startErr == nil {
		_ = os.Remove(previous)
		return nil
	}
	applyErr := fmt.Errorf("new version %s failed to start or pass health checks: %w: %s", target, startErr, strings.TrimSpace(string(startOutput)))
	rollbackErr := rollback(previous, binary, wasActive, snap, opts, deps)
	if rollbackErr != nil {
		return fmt.Errorf("upgrade failed: %v; CRITICAL: rollback failed: %w", applyErr, rollbackErr)
	}
	_ = writeUpgradeRecord(snap.Dir, opts.CurrentVersion, target, "rolled-back", deps.Now())
	return fmt.Errorf("upgrade failed: %v; rollback successful; running previous version: %s", applyErr, opts.CurrentVersion)
}

func rollback(previous, binary string, wasActive bool, snap snapshot, opts Options, deps Dependencies) error {
	if output, err := deps.Command("systemctl", "stop", opts.ServiceName); err != nil {
		return fmt.Errorf("stop service before restoring files: %w: %s", err, strings.TrimSpace(string(output)))
	}
	// SQLite snapshots contain the database state without its sidecars. Remove
	// the candidate's journals while the service is stopped, before restoring
	// the previous database, so SQLite cannot replay candidate writes into it.
	database := filepath.Join(opts.DataDir, filepath.FromSlash(constant.SqliteDBPath))
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if err := os.Remove(database + suffix); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove candidate SQLite sidecar %s: %w", suffix, err)
		}
	}
	failed := binary + ".failed"
	_ = os.Remove(failed)
	if err := os.Rename(binary, failed); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("preserve failed binary: %w", err)
	}
	if err := os.Rename(previous, binary); err != nil {
		backup := snap.Files[binary]
		info, backupErr := os.Stat(backup)
		if backup == "" || backupErr != nil {
			return fmt.Errorf("restore previous binary: %w (snapshot fallback unavailable: %v)", err, backupErr)
		}
		if backupErr = copyFile(backup, binary, info.Mode().Perm()); backupErr != nil {
			return fmt.Errorf("restore previous binary from snapshot: %w", backupErr)
		}
		if metadata, ok := snap.Metadata[binary]; ok {
			if backupErr = restoreFileMetadata(binary, metadata); backupErr != nil {
				return fmt.Errorf("restore previous binary ownership: %w", backupErr)
			}
		}
	}
	for _, path := range snap.Absent {
		if path == binary {
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove newly-created file %s during rollback: %w", path, err)
		}
	}
	for destination, source := range snap.Files {
		if destination == binary {
			continue
		}
		info, err := os.Stat(source)
		if err != nil {
			return fmt.Errorf("read snapshot %s: %w", source, err)
		}
		mode := info.Mode().Perm()
		private := destination == filepath.Join(opts.DataDir, constant.Hysteria2ConfigPath) ||
			destination == filepath.Join(opts.DataDir, filepath.FromSlash(constant.SqliteDBPath))
		if private {
			mode = 0600
		}
		if err := copyFile(source, destination, mode); err != nil {
			return fmt.Errorf("restore %s: %w", destination, err)
		}
		if metadata, ok := snap.Metadata[destination]; ok {
			if private {
				metadata.Mode = uint32(mode)
			}
			if err := restoreFileMetadata(destination, metadata); err != nil {
				return fmt.Errorf("restore metadata for %s: %w", destination, err)
			}
		}
	}
	if output, err := deps.Command("systemctl", "daemon-reload"); err != nil {
		return fmt.Errorf("reload restored systemd unit: %w: %s", err, strings.TrimSpace(string(output)))
	}
	if snap.ExitActive != nil {
		action := "stop"
		if *snap.ExitActive {
			action = "reload-or-restart"
		}
		if _, err := deps.Command("systemctl", action, deploy.ExitService); err != nil {
			return fmt.Errorf("restore local Exit service: %w", err)
		}
		active, err := serviceState(deploy.ExitService, deps)
		if err != nil || active != *snap.ExitActive {
			return fmt.Errorf("local Exit failed to restore its previous state: %v", err)
		}
	}
	if !wasActive {
		_ = os.Remove(failed)
		return nil
	}
	if output, err := deps.Command("systemctl", "start", opts.ServiceName); err != nil {
		return fmt.Errorf("restart previous service: %w: %s", err, strings.TrimSpace(string(output)))
	}
	if !serviceActive(opts.ServiceName, deps) {
		return errors.New("previous service did not become active after rollback")
	}
	if err := waitForPreviousHealthyPanel(opts, deps); err != nil {
		return fmt.Errorf("previous version health check: %w", err)
	}
	_ = os.Remove(failed)
	return nil
}

func serviceActive(name string, deps Dependencies) bool {
	active, err := serviceState(name, deps)
	return err == nil && active
}

func serviceState(name string, deps Dependencies) (bool, error) {
	output, err := deps.Command("systemctl", "is-active", name)
	state := strings.TrimSpace(string(output))
	if err == nil {
		if state != "active" {
			return false, fmt.Errorf("unexpected successful systemd state %q", state)
		}
		return true, nil
	}
	switch state {
	case "inactive", "failed", "deactivating":
		return false, nil
	default:
		return false, fmt.Errorf("systemctl is-active failed: %w: %s", err, state)
	}
}

func restartAndVerifyPrevious(opts Options, deps Dependencies) error {
	if output, err := deps.Command("systemctl", "start", opts.ServiceName); err != nil {
		return fmt.Errorf("start service: %w: %s", err, strings.TrimSpace(string(output)))
	}
	if !serviceActive(opts.ServiceName, deps) {
		return errors.New("service did not become active")
	}
	return waitForPreviousHealthyPanel(opts, deps)
}

func writeSystemdUnit(opts Options) error {
	directory := filepath.Dir(opts.SystemdUnitPath)
	temporary, err := os.CreateTemp(directory, ".h-ui.service.*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	content := fmt.Sprintf(`[Unit]
Description=BFT
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=root
WorkingDirectory=%s
Environment=HUI_DATA=%s/
Environment=GIN_MODE=release
ExecStart=%s/h-ui -p %s
Restart=on-failure
RestartSec=3s
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
`, opts.InstallDir, strings.TrimSuffix(opts.DataDir, "/"), opts.InstallDir, DefaultPanelPort)
	if _, err = temporary.WriteString(content); err != nil {
		_ = temporary.Close()
		return err
	}
	if err = temporary.Chmod(0644); err != nil {
		_ = temporary.Close()
		return err
	}
	if err = temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, opts.SystemdUnitPath)
}

func waitForHealthyPanel(opts Options, deps Dependencies) error {
	healthURL := opts.HealthURL
	if healthURL == "" {
		healthURL = panelHealthURL(filepath.Join(opts.DataDir, "data", "h_ui.db"), DefaultPanelPort)
	}
	return waitForPanelURL(healthURL, deps)
}

func waitForPreviousHealthyPanel(opts Options, deps Dependencies) error {
	healthURL := opts.HealthURL
	if healthURL == "" {
		healthURL = panelHealthURL(filepath.Join(opts.DataDir, "data", "h_ui.db"), "")
	}
	return waitForPanelURL(healthURL, deps)
}

func waitForPanelURL(healthURL string, deps Dependencies) error {
	var lastErr error
	for attempt := 0; attempt < panelHealthAttempts; attempt++ {
		if err := checkPanelHealth(healthURL); err == nil {
			return nil
		} else {
			lastErr = err
		}
		deps.Sleep(panelHealthInterval)
	}
	return lastErr
}

func panelHealthURL(database, forcedPort string) string {
	port, webContext, scheme := "8081", "/", "http"
	if db, err := sql.Open("sqlite", database); err == nil {
		defer db.Close()
		var value string
		if db.QueryRow(`SELECT value FROM config WHERE key='H_UI_WEB_PORT'`).Scan(&value) == nil && value != "" {
			port = value
		}
		if db.QueryRow(`SELECT value FROM config WHERE key='H_UI_WEB_CONTEXT'`).Scan(&value) == nil && value != "" {
			webContext = value
		}
		var certPath, keyPath string
		_ = db.QueryRow(`SELECT value FROM config WHERE key='H_UI_CRT_PATH'`).Scan(&certPath)
		_ = db.QueryRow(`SELECT value FROM config WHERE key='H_UI_KEY_PATH'`).Scan(&keyPath)
		if certPath != "" && keyPath != "" {
			scheme = "https"
		}
	}
	if forcedPort != "" {
		port = forcedPort
		scheme = "http"
	}
	if !strings.HasPrefix(webContext, "/") {
		webContext = "/" + webContext
	}
	if !strings.HasSuffix(webContext, "/") {
		webContext += "/"
	}
	return fmt.Sprintf("%s://127.0.0.1:%s%s", scheme, port, webContext)
}

func checkPanelHealth(endpoint string) error {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} // loopback probe only
	resp, err := client.Get(endpoint)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("panel returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if !strings.Contains(string(body), `<div id="app"></div>`) {
		return errors.New("panel HTML app marker is missing")
	}
	match := scriptPattern.FindSubmatch(body)
	if len(match) <= 1 {
		return errors.New("panel HTML frontend entry asset is missing")
	}
	base, _ := url.Parse(endpoint)
	asset, err := base.Parse(string(match[1]))
	if err != nil {
		return err
	}
	assetResp, err := client.Get(asset.String())
	if err != nil {
		return fmt.Errorf("load frontend entry asset: %w", err)
	}
	defer assetResp.Body.Close()
	if assetResp.StatusCode != http.StatusOK {
		return fmt.Errorf("frontend entry asset returned HTTP %d", assetResp.StatusCode)
	}
	return nil
}

func backupSQLiteDatabase(source, destination string) error {
	// VACUUM INTO accepts an empty destination. Reserve it privately before
	// SQLite writes any credentials to it.
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", source)
	if err != nil {
		return err
	}
	defer db.Close()
	quoted := strings.ReplaceAll(destination, "'", "''")
	if _, err := db.Exec("VACUUM INTO '" + quoted + "'"); err != nil {
		return err
	}
	check, err := sql.Open("sqlite", destination)
	if err != nil {
		return err
	}
	defer check.Close()
	var result string
	if err := check.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("backup integrity check: %s", result)
	}
	return nil
}

func copyFile(source, destination string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0750); err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	temp, err := os.CreateTemp(filepath.Dir(destination), ".restore-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := io.Copy(temp, input); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Chmod(mode); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, destination)
}

func writeUpgradeRecord(dir, current, target, status string, at time.Time) error {
	record := map[string]string{"current": current, "target": target, "status": status, "time": at.UTC().Format(time.RFC3339)}
	content, _ := json.MarshalIndent(record, "", "  ")
	return atomicRecord(filepath.Join(dir, "upgrade.json"), content)
}

func pruneBackups(root string, limit int) {
	if limit < 1 {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "upgrade-") {
			dirs = append(dirs, entry.Name())
		}
	}
	sort.Strings(dirs)
	for len(dirs) > limit {
		candidate := filepath.Clean(filepath.Join(root, dirs[0]))
		if filepath.Dir(candidate) == filepath.Clean(root) {
			_ = os.RemoveAll(candidate)
		}
		dirs = dirs[1:]
	}
}
