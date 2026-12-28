package beacon

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// These are the only fields the web editor can write. In particular there
// is no local secret path, independence flag or private recovery authority.
type connectionFields struct {
	URL, Username, Volume, Prefix, TempVolume, TempPrefix string
	BufferGB, RepairGB, UnpackGB                          uint64
	Drives, Events                                        []string `json:",omitempty"`
}
type connectionSpec struct {
	Kind, Binding string
	Name          string `json:",omitempty"`
	Disabled      bool   `json:",omitempty"`
	Fields        connectionFields
	Topic, Secret string
	Pin           netip.Addr
}
type webAccess struct {
	secret string
	pin    netip.Addr
	dial   func(context.Context, string, string) (net.Conn, error)
}

func (s connectionSpec) provider() Provider {
	f := s.Fields
	return Provider{Kind: s.Kind, URL: f.URL, Username: f.Username, Topic: s.Topic,
		Volume: f.Volume, Prefix: f.Prefix, TempVolume: f.TempVolume, TempPrefix: f.TempPrefix,
		BufferGB: f.BufferGB, RepairGB: f.RepairGB, UnpackGB: f.UnpackGB,
		web: &webAccess{secret: s.Secret, pin: s.Pin}}
}

var hostPart = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
var basePath = regexp.MustCompile(`^(/[a-zA-Z0-9_-][a-zA-Z0-9._-]*)*$`)
var addressError = errors.New("Use a service URL without credentials or a query. Use HTTPS, or HTTP on a private network.")

// Limit plain HTTP to a single tested LAN address. HTTPS retains the
// original host for certificate checks and can follow safe DNS rotation.
func endpoint(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 512 || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#%\\") || strings.HasSuffix(u.Host, ":") || !basePath.MatchString(u.Path) {
		return nil, addressError
	}
	if p := u.Port(); p != "" {
		n, e := strconv.ParseUint(p, 10, 16)
		if e != nil || n == 0 || n == 2375 || n == 2376 || strconv.Itoa(int(n)) != p {
			return nil, addressError
		}
	}
	name := strings.ToLower(u.Hostname())
	if ip, e := netip.ParseAddr(name); e == nil {
		if !safeServiceIP(ip, u.Scheme) {
			return nil, addressError
		}
	} else {
		if len(name) > 253 || name == "localhost" || strings.HasSuffix(name, ".localhost") || strings.ContainsAny(u.Host, "[]") {
			return nil, addressError
		}
		for _, part := range strings.Split(name, ".") {
			if !hostPart.MatchString(part) {
				return nil, addressError
			}
		}
	}
	return u, nil
}
func safeServiceIP(ip netip.Addr, scheme string) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.Zone() != "" || ip.String() == "168.63.129.16" || ip.String() == "fd00:ec2::254" {
		return false
	}
	if ip.Is4() && (ip.As4()[0] == 0 || ip.As4()[0] >= 224) {
		return false
	}
	if ip.Is6() && !ip.IsPrivate() && ip.As16()[0]&0xe0 != 0x20 {
		return false
	}
	return ip.IsPrivate() || scheme == "https"
}
func serviceIP(ctx context.Context, u *url.URL) (netip.Addr, error) {
	addrs, e := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if e != nil || len(addrs) == 0 {
		return netip.Addr{}, addressError
	}
	choice := addrs[0].Unmap()
	for _, ip := range addrs {
		if !safeServiceIP(ip, u.Scheme) {
			return netip.Addr{}, addressError
		}
		if ip.Unmap().Is4() {
			choice = ip.Unmap()
		}
	}
	return choice, nil
}
func (p Provider) dialService(ctx context.Context, network, addr string) (net.Conn, error) {
	u, e := endpoint(p.URL)
	if e != nil {
		return nil, addressError
	}
	host, port, e := net.SplitHostPort(addr)
	if e != nil || !strings.EqualFold(host, u.Hostname()) {
		return nil, addressError
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	ip, e := serviceIP(ctx, u)
	if e != nil || (u.Scheme == "http" && ip != p.web.pin) {
		return nil, addressError
	}
	dial := p.web.dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	return dial(ctx, network, net.JoinHostPort(ip.String(), port))
}

const webKeyFile = "connections.key"

var keyError = errors.New("Check the private connections key and database. Restore them together from the same backup.")

// Generate once, only on the first successful setup path. Never silently
// create a replacement key for encrypted settings. The directory is locked
// and app-private. Sync before committing a reference in SQLite.
func (s *State) connectionCipher(create bool) (cipher.AEAD, error) {
	if !s.attached() {
		return nil, keyError
	}
	path := filepath.Join(s.directory.Name(), webKeyFile)
	if create {
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e == nil {
			key := make([]byte, 32)
			rand.Read(key)
			_, e = f.Write(key)
			if e == nil {
				e = f.Sync()
			}
			if f.Close() != nil || e != nil {
				return nil, keyError
			}
		} else if !os.IsExist(e) {
			return nil, keyError
		}
		if s.directory.Sync() != nil {
			return nil, keyError
		}
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode() != 0600 {
		return nil, keyError
	}
	key, err := readLocal(path, 32, true)
	if err != nil || len(key) != 32 {
		return nil, keyError
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, keyError
	}
	return cipher.NewGCMWithRandomNonce(block)
}

const webKey = "settings/connections/v1"

func (s *State) loadConnections() (map[string]connectionSpec, error) {
	settings := map[string]connectionSpec{}
	var data []byte
	if e := s.get(webKey, &data); e != nil {
		return nil, keyError
	}
	if data == nil {
		return settings, nil
	}
	box, e := s.connectionCipher(false)
	if e != nil {
		return nil, e
	}
	b, e := box.Open(nil, nil, data, []byte(webKey))
	if e != nil || json.Unmarshal(b, &settings) != nil || settings == nil {
		return nil, keyError
	}
	return settings, nil
}
func (s *State) saveConnections(settings map[string]connectionSpec) error {
	var old []byte
	if s.get(webKey, &old) != nil {
		return keyError
	}
	box, e := s.connectionCipher(old == nil)
	if e != nil {
		return e
	}
	if old != nil {
		if _, e = box.Open(nil, nil, old, []byte(webKey)); e != nil {
			return keyError
		}
	}
	b, e := json.Marshal(settings)
	if e != nil {
		return keyError
	}
	return s.save(webKey, box.Seal(nil, nil, b, []byte(webKey)))
}
