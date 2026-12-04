package webterm

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// browserOrigin is the exact origin allowed to open the WebSocket.
type browserOrigin struct {
	scheme string
	host   string
}

func parseOrigin(raw string) (browserOrigin, error) {
	if raw == "" || raw == "null" {
		return browserOrigin{}, errors.New("origin is required")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") {
		return browserOrigin{}, errors.New("invalid origin")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return browserOrigin{}, errors.New("origin must use http or https")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || !validOriginHost(host, strings.HasPrefix(u.Host, "[")) {
		return browserOrigin{}, errors.New("invalid origin host")
	}
	port := u.Port()
	if port == "" {
		if strings.HasSuffix(u.Host, ":") {
			return browserOrigin{}, errors.New("invalid origin port")
		}
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	} else {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return browserOrigin{}, errors.New("invalid origin port")
		}
		port = strconv.FormatUint(n, 10)
	}
	return browserOrigin{scheme: scheme, host: net.JoinHostPort(host, port)}, nil
}

// The host is also written to the Content-Security-Policy header.
func validOriginHost(host string, bracketed bool) bool {
	if bracketed || strings.Contains(host, ":") {
		return bracketed && strings.Contains(host, ":") && net.ParseIP(host) != nil
	}
	return strings.IndexFunc(host, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-')
	}) == -1
}

func (o browserOrigin) String() string {
	return o.scheme + "://" + o.host
}

func (o browserOrigin) matches(raw string) bool {
	v, err := parseOrigin(raw)
	if err != nil {
		return false
	}
	if v == o {
		return true
	}
	if o.loopback() && v.loopback() && o.scheme == v.scheme {
		_, oPort, err1 := net.SplitHostPort(o.host)
		_, vPort, err2 := net.SplitHostPort(v.host)
		return err1 == nil && err2 == nil && oPort == vPort
	}
	return false
}

func (o browserOrigin) loopback() bool {
	host, _, err := net.SplitHostPort(o.host)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (o browserOrigin) websocketURL() string {
	if o.scheme == "https" {
		return "wss://" + o.host
	}
	return "ws://" + o.host
}

// hasSubprotocol reports whether the client offered exactly the required
// subprotocol. Header values are comma separated token lists.
func hasSubprotocol(values []string, want string) bool {
	for _, value := range values {
		for _, token := range strings.Split(value, ",") {
			if strings.TrimSpace(token) == want {
				return true
			}
		}
	}
	return false
}
