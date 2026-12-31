package localexit

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"h-ui/deploy"
)

const unitPath = "/etc/systemd/system/" + deploy.ExitService

func defaultWAN(data []byte) (string, error) {
	var routes []struct {
		Dev string `json:"dev"`
	}
	if json.Unmarshal(data, &routes) != nil || len(routes) != 1 || routes[0].Dev == "" || routes[0].Dev == "lo" {
		return "", errors.New("local Exit requires one unambiguous default IPv4 uplink")
	}
	return routes[0].Dev, nil
}

// Never adopt an unrelated unit, drop-in, or a stale state directory.
func inspectSetup() (bool, error) {
	info, err := os.Lstat(unitPath)
	installed := err == nil
	if installed {
		if !info.Mode().IsRegular() {
			return false, errors.New("unexpected local Exit unit type")
		}
		data, err := os.ReadFile(unitPath)
		if err != nil || !deploy.ManagedExitUnit(string(data)) {
			return false, errors.New("preserving nonstandard local Exit unit")
		}
	} else if !os.IsNotExist(err) {
		return false, err
	}
	out, err := networkCommand("", "systemctl", "show", "-p", "FragmentPath", "-p", "DropInPaths", deploy.ExitService)
	if err != nil {
		return false, err
	}
	for _, field := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if field == "DropInPaths=" || field == "FragmentPath=" || installed && field == "FragmentPath="+unitPath {
			continue
		}
		return false, errors.New("preserving conflicting local Exit service or override")
	}
	info, err = os.Lstat(StateDir)
	if !installed && os.IsNotExist(err) {
		return false, nil
	}
	if err != nil || !installed || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return false, errors.New("preserving partial or unprotected local Exit state in " + StateDir + "; inspect before setup")
	}
	return true, nil
}

func Setup(check bool) error {
	if os.Geteuid() != 0 {
		return errors.New("local Exit setup requires root")
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return errors.New("local Exit requires systemd")
	}
	if !check {
		self, err := os.Executable()
		if err != nil || self != "/usr/local/h-ui/h-ui" {
			return errors.New("run setup from the installed /usr/local/h-ui/h-ui binary")
		}
	}
	if err := ensureExitTools(check, exec.LookPath, runAPT); err != nil {
		return err
	}
	installed, err := inspectSetup()
	if err != nil {
		return err
	}
	link, tableExists, err := detectResources()
	if err != nil {
		return err
	}
	if err = configureHost(true); err != nil {
		return err
	}
	if installed {
		_, pool, peers, _, err := loadNetwork()
		if err != nil {
			return err
		}
		if err = preflightNetwork(pool, peers); err != nil {
			return err
		}
	} else {
		if link || tableExists {
			return errors.New("local Exit network resources already exist")
		}
		routes, err := networkCommand("", "ip", "-j", "-4", "route", "show", "default")
		if err != nil {
			return err
		}
		wan, err := defaultWAN(routes)
		if err != nil {
			return err
		}
		all, err := networkCommand("", "ip", "-4", "-j", "route", "show", "table", "all")
		if err != nil {
			return err
		}
		pool, err := selectTunnel(all)
		if err != nil {
			return err
		}
		if err = preflightNetwork(pool, nil); err != nil {
			return err
		}
		if !check {
			if err = writeInitialState(Settings{WAN: wan, Tunnel: pool.String()}); err != nil {
				return err
			}
		}
	}
	if check {
		return nil
	}
	if err = configureHost(false); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "--now", deploy.ExitService}, {"is-active", "--quiet", deploy.ExitService}} {
		cmd := exec.Command("systemctl", args...)
		cmd.Stderr = os.Stderr
		if err = cmd.Run(); err != nil {
			return fmt.Errorf("local Exit %s: %w; check journalctl -u %s and retry bft setup-local-exit", args[0], err, deploy.ExitService)
		}
	}
	if installed && link {
		if _, err := networkCommand("", "systemctl", "reload", deploy.ExitService); err != nil {
			return err
		}
	}
	fmt.Println("Local BFT Exit is active. Existing keys and Peers are preserved.")
	return nil
}

func writeInitialState(settings Settings) error {
	key, err := GeneratePrivateKey()
	if err != nil {
		return err
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	if err = os.Mkdir(StateDir, 0700); err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			for _, name := range []string{"settings.json", "peers.json", PrivateKeyFile} {
				os.Remove(filepath.Join(StateDir, name))
			}
			os.Remove(StateDir)
		}
	}()
	for name, content := range map[string][]byte{"settings.json": data, PrivateKeyFile: key, "peers.json": []byte("[]\n")} {
		if err = os.WriteFile(filepath.Join(StateDir, name), content, 0600); err != nil {
			return err
		}
	}
	unit, err := os.OpenFile(unitPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = unit.WriteString(strings.ReplaceAll(deploy.LocalExitUnit, "\r\n", "\n"))
	if err = errors.Join(err, unit.Close()); err != nil {
		os.Remove(unitPath)
		return err
	}
	complete = true
	return nil
}

func selectTunnel(data []byte) (netip.Prefix, error) {
	var routes []struct {
		Dst string `json:"dst"`
	}
	if err := json.Unmarshal(data, &routes); err != nil {
		return netip.Prefix{}, err
	}
	occupied := []netip.Prefix{netip.MustParsePrefix("10.77.0.0/24")}
	for _, r := range routes {
		if r.Dst == "" || r.Dst == "default" || r.Dst == "0.0.0.0/0" {
			continue
		}
		prefix, err := netip.ParsePrefix(r.Dst)
		if err != nil {
			ip, e := netip.ParseAddr(r.Dst)
			if e != nil {
				return netip.Prefix{}, err
			}
			prefix = netip.PrefixFrom(ip, 32)
		}
		occupied = append(occupied, prefix)
	}
	var seed [2]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return netip.Prefix{}, err
	}
	// Prefer the historical range. Try common home LAN space last.
	for _, pool := range []netip.Prefix{privateTunnelRange, netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16")} {
		busy := make([]bool, 1<<(24-pool.Bits()))
		base := pool.Addr().As4()
		offset := int(base[1])<<8 | int(base[2])
		covered := false
		for _, prefix := range occupied {
			if !prefix.Overlaps(pool) {
				continue
			}
			if prefix.Bits() <= pool.Bits() {
				covered = true
				break
			}
			b := prefix.Masked().Addr().As4()
			start := (int(b[1])<<8 | int(b[2])) - offset
			for i := start; i < start+(1<<max(0, 24-prefix.Bits())); i++ {
				busy[i] = true
			}
		}
		if covered {
			continue
		}
		for n := range busy {
			i := (int(seed[0])<<8 + int(seed[1]) + n) % len(busy)
			if !busy[i] {
				slot := offset + i
				return netip.PrefixFrom(netip.AddrFrom4([4]byte{base[0], byte(slot >> 8), byte(slot), 1}), 24), nil
			}
		}
	}
	return netip.Prefix{}, errors.New("no available local Exit /24 in 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16; check host routes")
}
