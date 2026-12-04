package webterm

import (
	"errors"
	"net"
	"strings"
	"time"
)

// Config describes a web terminal adapter.
type Config struct {
	SSHAddress string
	HostKey    string
	Origin     string
	SSHHost    string
	SSHPort    int

	// TrustLoopbackProxy allows a public HTTPS origin behind a proxy that sets X-Real-IP.
	TrustLoopbackProxy bool

	MaxSessions       int
	MaxPerSource      int
	AttemptsPerMinute int
	OutputWindow      int
	SetupTimeout      time.Duration
	AckTimeout        time.Duration
	WriteTimeout      time.Duration
}

func (c *Config) applyDefaults() {
	if c.MaxSessions == 0 {
		c.MaxSessions = 2
	}
	if c.MaxPerSource == 0 {
		c.MaxPerSource = 2
	}
	if c.AttemptsPerMinute == 0 {
		c.AttemptsPerMinute = 30
	}
	if c.OutputWindow == 0 {
		c.OutputWindow = defaultOutputWindow
	}
	if c.SetupTimeout == 0 {
		c.SetupTimeout = 20 * time.Second
	}
	if c.AckTimeout == 0 {
		c.AckTimeout = 10 * time.Second
	}
	if c.WriteTimeout == 0 {
		c.WriteTimeout = 10 * time.Second
	}
	if c.SSHPort == 0 {
		c.SSHPort = 2222
	}
}

func (c *Config) validate() error {
	if c.SSHAddress == "" || c.HostKey == "" {
		return errors.New("SSH address and host key are required")
	}
	host, _, err := net.SplitHostPort(c.SSHAddress)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("SSH address must be loopback")
	}
	if c.MaxSessions < 1 || c.MaxSessions > 128 {
		return errors.New("max sessions must be between 1 and 128")
	}
	if c.MaxPerSource < 1 || c.MaxPerSource > c.MaxSessions {
		return errors.New("per-source sessions must be between 1 and the session limit")
	}
	if c.AttemptsPerMinute < 1 || c.AttemptsPerMinute > 10000 {
		return errors.New("attempt limit must be between 1 and 10000 per minute")
	}
	if c.OutputWindow < maxInputSize || c.OutputWindow > 4*1024*1024 {
		return errors.New("output window must be between 16 KiB and 4 MiB")
	}
	if c.SetupTimeout < time.Second || c.SetupTimeout > time.Minute {
		return errors.New("setup timeout must be between 1 second and 1 minute")
	}
	if c.AckTimeout < time.Second || c.AckTimeout > 2*time.Minute {
		return errors.New("acknowledgment timeout must be between 1 second and 2 minutes")
	}
	if c.WriteTimeout < time.Second || c.WriteTimeout > time.Minute {
		return errors.New("write timeout must be between 1 second and 1 minute")
	}
	if c.SSHHost == "" || strings.ContainsAny(c.SSHHost, " \t\r\n") {
		return errors.New("SSH host is required")
	}
	if c.SSHPort < 1 || c.SSHPort > 65535 {
		return errors.New("SSH port must be between 1 and 65535")
	}
	return nil
}
