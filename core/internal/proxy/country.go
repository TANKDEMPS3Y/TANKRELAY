package proxy

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/logx"
)

const (
	countryProbeLimit   = 3
	countryProbeBudget  = 3 * time.Second
	countrySelectionTTL = 30 * time.Minute
)

// Bound simultaneous test connections across all country supervisors.
var countryProbeSlots = make(chan struct{}, 8)

type countryMeasurement struct {
	server  Candidate
	session proxySession
	latency time.Duration
}

// NewCountryController only accepts addresses from the current country list.
// A previous address that disappeared or changed country is never dialed.
func NewCountryController(ctx context.Context, code, path string, cfg ControllerConfig) (*Controller, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 2 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" || cfg.WarpOnly || cfg.Fallback != nil || cfg.Pass == nil || strings.TrimSpace(cfg.Pass.RawToken) == "" {
		return nil, fmt.Errorf("country controller requires a country, a pass and an exclusive route")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	location := FilterTargets(cfg.Location, []string{code})
	if len(location) == 0 {
		return nil, fmt.Errorf("no CONNECT servers for %s", code)
	}
	cfg.Location, cfg.ChosenLocation, cfg.Failover = location, true, NewServerFailover(path)
	selected, _ := pickInFirstCity(location, func(Candidate) bool { return true })
	fresh := false
	if previous, ok := PersistedSelection(path, code); ok && strings.EqualFold(previous.CountryCode, code) {
		for _, s := range location {
			if strings.EqualFold(s.Addr, previous.Addr) {
				selected = s
				if info, err := os.Stat(path); err == nil {
					age := time.Since(info.ModTime())
					fresh = age >= 0 && age < countrySelectionTTL
				}
				break
			}
		}
	}
	var warm proxySession
	preferH2 := len(cfg.Transports) == 0 || cfg.Transports[0] == TransportH2
	if !fresh && len(location) > 1 && preferH2 {
		choices := countrySample(selected, location)
		if len(choices) > 1 {
			best := measureCountry(ctx, choices, cfg.Pass.RawToken, cfg.Timeout)
			if best.session != nil {
				selected, warm = best.server, best.session
				logx.Info("country CONNECT measured country=%s candidates=%d latency=%s", code, len(choices), best.latency.Round(time.Millisecond))
			}
		}
	}
	url, err := NormalizeURL(selected.Addr)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		if warm != nil {
			_ = warm.Close()
		}
		return nil, err
	}
	cfg.Server, cfg.ProxyURL = selected, url
	controller, err := newController(cfg, warm)
	if err != nil {
		// Force a fresh choice on the supervisor's next startup attempt.
		if path != "" {
			_ = os.Remove(path)
		}
		return nil, err
	}
	if !fresh && (warm != nil || len(location) == 1 || !preferH2) {
		if err := SaveSelection(path, selected); err != nil {
			logx.Warn("saving country selection failed country=%s err=%s", code, logx.Err(err))
		}
	}
	return controller, nil
}

// Include the previous choice and prefer other cities over more addresses
// in the same city. Duplicate DNS names should not get extra probes.
func countrySample(first Candidate, location []Candidate) []Candidate {
	sample := []Candidate{first}
	seen := map[string]bool{strings.ToLower(first.Addr): true}
	city := func(c Candidate) string { return c.CityCode + ":" + c.CityName }
	cities := map[string]bool{city(first): true}
	for _, distinct := range []bool{true, false} {
		for _, server := range location {
			key := strings.ToLower(server.Addr)
			if seen[key] || distinct && cities[city(server)] {
				continue
			}
			seen[key], cities[city(server)] = true, true
			sample = append(sample, server)
			if len(sample) == countryProbeLimit {
				return sample
			}
		}
	}
	return sample
}

// Time CONNECT through the exit on established sessions. Reuse the winner,
// close the others, and stop waiting shortly after the first usable result.
func measureCountry(parent context.Context, choices []Candidate, token string, timeout time.Duration) countryMeasurement {
	ctx, cancel := context.WithTimeout(parent, countryProbeBudget)
	defer cancel()
	dial := pingSessionDialer
	results := make(chan countryMeasurement)
	for _, server := range choices {
		go func() {
			select {
			case countryProbeSlots <- struct{}{}:
				defer func() { <-countryProbeSlots }()
			case <-ctx.Done():
				return
			}
			result := countryMeasurement{server: server}
			u, err := NormalizeURL(server.Addr)
			if err == nil && ctx.Err() == nil {
				noteRecommended(u, false)
				session, err := dial(ctx, u, token, timeout)
				if err == nil {
					stop := context.AfterFunc(ctx, func() { _ = session.Close() })
					delay, err := measureSession(ctx, session)
					if stop() {
						if err == nil && isSessionAlive(session) {
							result.session, result.latency = session, delay
						} else {
							_ = session.Close()
						}
					}
				}
			}
			select {
			case results <- result:
			case <-ctx.Done():
				if result.session != nil {
					_ = result.session.Close()
				}
			}
		}()
	}
	var best countryMeasurement
	var grace <-chan time.Time
	for range choices {
		select {
		case <-ctx.Done():
			return best
		case <-grace:
			return best
		case result := <-results:
			if result.session == nil {
				continue
			}
			if best.session == nil {
				grace = time.After(250 * time.Millisecond)
			} else if result.latency >= best.latency {
				_ = result.session.Close()
				continue
			} else {
				_ = best.session.Close()
			}
			best = result
		}
	}
	return best
}
