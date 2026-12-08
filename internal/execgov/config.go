// Package execgov provides execution governance: frozen run policies, wall-clock
// and idle supervision, unified termination reasons, and command execution.
package execgov

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"
)

// Kind identifies one governed execution family.
type Kind string

const (
	KindAgentRun      Kind = "agent.run"
	KindPerceptionRun Kind = "perception.run"
	KindSCVSubprocess Kind = "scv.subprocess"
	KindSCVEmbed      Kind = "scv.embed"
	KindKBQuery       Kind = "kbcli.query"
	KindKBIndex       Kind = "kbcli.index"
	KindKBRebuild     Kind = "kbcli.rebuild"
	KindCommand       Kind = "tool.command"
	KindToolTest      Kind = "tool.test"
)

// AllKinds returns every governed execution kind.
func AllKinds() []Kind {
	return []Kind{
		KindAgentRun, KindPerceptionRun, KindSCVSubprocess, KindSCVEmbed,
		KindKBQuery, KindKBIndex, KindKBRebuild,
		KindCommand, KindToolTest,
	}
}

// SettingKey stores the typed policy blob.
const SettingKey = "execgov.policies"

const (
	maxWallClock   = 48 * time.Hour
	maxIdleTimeout = 24 * time.Hour
	maxGracePeriod = 5 * time.Minute
)

// PolicyDTO is the persisted JSON shape. Durations are seconds.
type PolicyDTO struct {
	WallClockSeconds   int `json:"wall_clock_seconds"`
	IdleTimeoutSeconds int `json:"idle_timeout_seconds"`
	GracePeriodSeconds int `json:"grace_period_seconds"`
}

// Policy is the runtime shape.
type Policy struct {
	WallClock   time.Duration
	IdleTimeout time.Duration
	GracePeriod time.Duration
}

// Config is the persisted policy set.
type Config struct {
	Version  int                `json:"version"`
	Policies map[Kind]PolicyDTO `json:"policies"`
}

// DefaultConfig returns shipped defaults.
func DefaultConfig() Config {
	return Config{
		Version: 1,
		Policies: map[Kind]PolicyDTO{
			KindAgentRun:      {WallClockSeconds: 4 * 3600, IdleTimeoutSeconds: 15 * 60, GracePeriodSeconds: 30},
			KindPerceptionRun: {WallClockSeconds: 4 * 3600, IdleTimeoutSeconds: 15 * 60, GracePeriodSeconds: 30},
			KindSCVSubprocess: {WallClockSeconds: 12 * 3600, IdleTimeoutSeconds: 60 * 60, GracePeriodSeconds: 30},
			KindSCVEmbed:      {WallClockSeconds: 12 * 3600, IdleTimeoutSeconds: 60 * 60, GracePeriodSeconds: 30},
			KindKBQuery:       {WallClockSeconds: 600, IdleTimeoutSeconds: 0, GracePeriodSeconds: 5},
			KindKBIndex:       {WallClockSeconds: 4 * 3600, IdleTimeoutSeconds: 60 * 60, GracePeriodSeconds: 30},
			KindKBRebuild:     {WallClockSeconds: 4 * 3600, IdleTimeoutSeconds: 60 * 60, GracePeriodSeconds: 30},
			KindCommand:       {WallClockSeconds: 30 * 60, IdleTimeoutSeconds: 10 * 60, GracePeriodSeconds: 30},
			KindToolTest:      {WallClockSeconds: 30 * 60, IdleTimeoutSeconds: 10 * 60, GracePeriodSeconds: 30},
		},
	}
}

// Parse decodes a stored config blob.
func Parse(raw []byte) (Config, error) {
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, err
	}
	if cfg.Policies == nil {
		return cfg, errors.New("execgov: policies must be an object")
	}
	return cfg, nil
}

// Marshal encodes a config blob.
func Marshal(cfg Config) ([]byte, error) {
	return json.Marshal(cfg)
}

// Normalize fills missing kinds and clamps unknown top-level fields.
func (cfg Config) Normalize() Config {
	def := DefaultConfig()
	out := Config{Version: cfg.Version, Policies: map[Kind]PolicyDTO{}}
	if out.Version <= 0 {
		out.Version = def.Version
	}
	for kind, policy := range def.Policies {
		out.Policies[kind] = policy
	}
	for kind, policy := range cfg.Policies {
		out.Policies[kind] = policy
	}
	return out
}

// Validate rejects unknown kinds and invalid bounds.
func Validate(cfg Config) error {
	known := map[Kind]bool{}
	for _, kind := range AllKinds() {
		known[kind] = true
	}
	for kind, p := range cfg.Policies {
		if !known[kind] {
			return fmt.Errorf("execgov: unknown kind %q", kind)
		}
		wallSeconds := p.WallClockSeconds
		idleSeconds := p.IdleTimeoutSeconds
		graceSeconds := p.GracePeriodSeconds
		if wallSeconds <= 0 || wallSeconds > int(maxWallClock/time.Second) {
			return fmt.Errorf("execgov: %s wall_clock_seconds must be 1..%d", kind, int(maxWallClock/time.Second))
		}
		if idleSeconds < 0 || idleSeconds > int(maxIdleTimeout/time.Second) {
			return fmt.Errorf("execgov: %s idle_timeout_seconds must be 0..%d", kind, int(maxIdleTimeout/time.Second))
		}
		if idleSeconds >= wallSeconds && idleSeconds > 0 {
			return fmt.Errorf("execgov: %s idle_timeout_seconds must be below wall_clock_seconds", kind)
		}
		if graceSeconds < 0 || graceSeconds > int(maxGracePeriod/time.Second) {
			return fmt.Errorf("execgov: %s grace_period_seconds must be 0..%d", kind, int(maxGracePeriod/time.Second))
		}
	}
	return nil
}

// Policy returns the runtime policy for one kind.
func (cfg Config) Policy(kind Kind) Policy {
	p, ok := cfg.Policies[kind]
	if !ok {
		p = DefaultConfig().Policies[kind]
	}
	return Policy{
		WallClock:   time.Duration(p.WallClockSeconds) * time.Second,
		IdleTimeout: time.Duration(p.IdleTimeoutSeconds) * time.Second,
		GracePeriod: time.Duration(p.GracePeriodSeconds) * time.Second,
	}
}

// Provider supplies frozen policies at run start.
type Provider interface {
	Config() Config
	Policy(kind Kind) Policy
}

// StaticProvider serves a fixed config.
type StaticProvider struct {
	cfg Config
}

// NewStaticProvider builds a fixed provider.
func NewStaticProvider(cfg Config) *StaticProvider {
	return &StaticProvider{cfg: cfg.Normalize()}
}

// Config implements Provider.
func (p *StaticProvider) Config() Config { return p.cfg }

// Policy implements Provider.
func (p *StaticProvider) Policy(kind Kind) Policy { return p.cfg.Policy(kind) }

// SettingReader is the settings surface consumed by SettingsProvider.
type SettingReader interface {
	GetSetting(key string) string
}

// SettingsProvider reads the policy blob hot from settings.
type SettingsProvider struct {
	st SettingReader
}

// NewSettingsProvider builds a settings-backed provider.
func NewSettingsProvider(st SettingReader) *SettingsProvider {
	return &SettingsProvider{st: st}
}

// Config implements Provider. Invalid stored JSON falls back to defaults.
func (p *SettingsProvider) Config() Config {
	if p == nil || p.st == nil {
		return DefaultConfig()
	}
	raw := p.st.GetSetting(SettingKey)
	if raw == "" {
		return DefaultConfig()
	}
	cfg, err := Parse([]byte(raw))
	if err != nil {
		return DefaultConfig()
	}
	cfg = cfg.Normalize()
	if err := Validate(cfg); err != nil {
		return DefaultConfig()
	}
	return cfg
}

// Policy implements Provider.
func (p *SettingsProvider) Policy(kind Kind) Policy { return p.Config().Policy(kind) }

type settingStub struct {
	value string
}

func (s *settingStub) GetSetting(string) string { return s.value }
