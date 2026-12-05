package service

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"h-ui/model/bo"
	"h-ui/model/constant"
	"h-ui/model/vo"
)

const maxSharedTrustSize = 2 << 20
const maxNodeTrustSize = 64 << 10

func normalizeOutboundTrust(node *bo.XrayManagedOutbound) {
	switch node.Protocol {
	case "hy2":
		if node.CAMode == "" && node.HY2CA != "" {
			node.CAMode, node.CAPEM = "custom", node.HY2CA
		}
	case "vless":
		if node.CAMode == "" && node.UseCustomCA {
			node.CAMode = "shared"
		}
	default:
		node.CAMode = ""
	}
	if node.CAMode != "custom" {
		node.CAPEM = ""
	}
	node.HY2CA, node.UseCustomCA = "", false
}

func validateOutboundTrustChoice(node bo.XrayManagedOutbound) error {
	switch node.CAMode {
	case "":
		if node.Protocol == "hy2" {
			return errors.New("select a shared or custom certificate for HY2")
		}
	case "shared":
		return nil
	case "custom":
		if len(node.CAPEM) > maxNodeTrustSize {
			return errors.New("custom CA exceeds 64 KiB")
		}
		_, _, err := parseOutboundTrust([]byte(node.CAPEM))
		return err
	default:
		return errors.New("unsupported outbound CA mode")
	}
	return nil
}

func validateSharedOutboundTrust(settings bo.XraySettings) error {
	for _, node := range settings.Outbounds {
		if node.Enabled && node.CAMode == "shared" {
			if status := XrayCAStatus(); !status.Valid {
				return fmt.Errorf("shared CA is unavailable or invalid: %s", status.Error)
			}
			break
		}
	}
	return nil
}

func hy2OutboundTrust(node bo.XrayManagedOutbound) ([]byte, error) {
	normalizeOutboundTrust(&node)
	if node.CAMode == "shared" {
		data, err := readPublicCertificate(managedXrayPaths.ca)
		if err != nil {
			return nil, err
		}
		clean, _, err := parseOutboundTrust(data)
		return clean, err
	}
	if node.CAMode == "custom" {
		clean, _, err := parseOutboundTrust([]byte(node.CAPEM))
		return clean, err
	}
	return nil, errors.New("HY2 requires an explicit trust certificate")
}

// Only public certificate blocks are retained. A trusted leaf also works as
// an explicit trust anchor for a self-signed or privately imported endpoint.
func parseOutboundTrust(data []byte) ([]byte, vo.XrayCAStatusVo, error) {
	var clean bytes.Buffer
	var first *x509.Certificate
	now := time.Now()
	const header = "-----BEGIN CERTIFICATE-----"
	const footer = "-----END CERTIFICATE-----"
	for rest := bytes.TrimSpace(data); len(rest) > 0; rest = bytes.TrimSpace(rest) {
		if !bytes.HasPrefix(rest, []byte(header)) {
			return nil, vo.XrayCAStatusVo{}, errors.New("upload a PEM certificate or chain without a private key")
		}
		end := bytes.Index(rest, []byte(footer))
		if end < 0 {
			return nil, vo.XrayCAStatusVo{}, errors.New("incomplete PEM certificate")
		}
		end += len(footer)
		block, _ := pem.Decode(rest[:end])
		if block == nil || len(block.Headers) != 0 || bytes.Contains(rest[len(header):end], []byte("-----BEGIN")) {
			return nil, vo.XrayCAStatusVo{}, errors.New("invalid PEM certificate")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
			return nil, vo.XrayCAStatusVo{}, errors.New("certificate is invalid or outside its validity period")
		}
		if first == nil {
			first = cert
		}
		_ = pem.Encode(&clean, &pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
		rest = rest[end:]
	}
	if first == nil {
		return nil, vo.XrayCAStatusVo{}, errors.New("no public certificate found")
	}
	sum := sha256.Sum256(first.Raw)
	return clean.Bytes(), vo.XrayCAStatusVo{
		Exists: true, Valid: true, Subject: first.Subject.String(), Fingerprint: strings.ToUpper(hex.EncodeToString(sum[:])),
	}, nil
}

func readPublicCertificate(path string) ([]byte, error) {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	for _, root := range []string{"/dev", "/proc", "/sys"} {
		if path == root || strings.HasPrefix(path, root+"/") {
			return nil, errors.New("certificate path must point to a regular PEM file")
		}
	}
	before, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() <= 0 || before.Size() > maxSharedTrustSize {
		return nil, errors.New("certificate path must point to a nonempty regular PEM file of at most 2 MiB")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) {
		return nil, errors.New("certificate file changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSharedTrustSize+1))
	if len(data) > maxSharedTrustSize {
		return nil, errors.New("certificate file exceeds 2 MiB")
	}
	return data, err
}

func ImportXrayCA(path string) (vo.XrayCAStatusVo, error) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) {
		return vo.XrayCAStatusVo{}, errors.New("enter the absolute path to a public certificate PEM on this server")
	}
	data, err := readPublicCertificate(path)
	if err != nil {
		return vo.XrayCAStatusVo{}, errors.New("could not read a regular PEM certificate at the supplied server path")
	}
	return SaveXrayCA(data)
}

func SaveXrayCA(data []byte) (vo.XrayCAStatusVo, error) {
	if len(data) > maxSharedTrustSize {
		return vo.XrayCAStatusVo{}, errors.New("certificate file exceeds 2 MiB")
	}
	clean, status, err := parseOutboundTrust(data)
	if err != nil {
		return status, err
	}
	xrayOperationMutex.Lock()
	defer xrayOperationMutex.Unlock()
	active, err := loadXraySettings(constant.XrayActiveConfig)
	if err != nil {
		return vo.XrayCAStatusVo{}, err
	}
	path := managedXrayPaths.ca
	old, readErr := readPublicCertificate(path)
	if readErr != nil && !os.IsNotExist(readErr) {
		// A corrupt or empty previous upload still needs to be replaceable.
		info, statErr := os.Lstat(path)
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > maxSharedTrustSize {
			return vo.XrayCAStatusVo{}, errors.New("could not snapshot the existing shared certificate")
		}
		old, readErr = os.ReadFile(path)
		if readErr != nil {
			return vo.XrayCAStatusVo{}, errors.New("could not snapshot the existing shared certificate")
		}
	}
	if bytes.Equal(old, clean) {
		return status, nil
	}
	write := func(pemData []byte) error {
		if err := atomicWriteFile(path, pemData, 0640); err != nil {
			return err
		}
		if _, err := user.Lookup(constant.XrayServiceUser); err == nil {
			return setXrayOwnership(path)
		}
		return nil
	}
	restore := func() error {
		if os.IsNotExist(readErr) {
			err := os.Remove(path)
			if !os.IsNotExist(err) {
				return err
			}
			return nil
		}
		return write(old)
	}
	if err := write(clean); err != nil {
		return vo.XrayCAStatusVo{}, errors.Join(err, restore())
	}
	runtime := xrayRuntimeFactory()
	for _, node := range active.Outbounds {
		if !node.Enabled || node.Protocol != "vless" || node.CAMode != "shared" {
			continue
		}
		if runtime.IsRunning() {
			reload := func() error {
				if err := runtime.Restart(); err != nil {
					return err
				}
				return runtime.Ready()
			}
			if err := reload(); err != nil {
				restoreErr := restore()
				if restoreErr != nil {
					return vo.XrayCAStatusVo{}, fmt.Errorf("reload shared CA for Xray: %v; restore previous certificate: %w", err, restoreErr)
				}
				if rollbackErr := reload(); rollbackErr != nil {
					return vo.XrayCAStatusVo{}, fmt.Errorf("reload shared CA for Xray: %v; restart with previous certificate: %w", err, rollbackErr)
				}
				return vo.XrayCAStatusVo{}, fmt.Errorf("reload shared CA for Xray: %w; previous certificate restored", err)
			}
		}
		break
	}
	hy2Adapters.reconcileTrust(active, true)
	return status, nil
}
