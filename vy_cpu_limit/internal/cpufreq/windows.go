//go:build windows

package cpufreq

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// winProvider implements Provider via powercfg. Windows does not expose
// MHz limits; processor performance is bounded by the "minimum/maximum
// processor state" percentage of the active power scheme, so limits are
// reported in UnitPercent. Governors map to power schemes.
// POL-R12, POL-R13
type winProvider struct{}

func newProvider() Provider { return &winProvider{} }

func powercfg(args ...string) (string, error) {
	out, err := exec.Command("powercfg", args...).CombinedOutput()
	return string(out), err
}

var (
	reScheme   = regexp.MustCompile(`GUID:\s+([0-9a-fA-F-]+)\s+\((.+)\)`)
	reSetting  = regexp.MustCompile(`Power Setting GUID:\s+([0-9a-fA-F-]+)`)
	reACValue  = regexp.MustCompile(`Current AC Power Setting Index:\s+0x([0-9a-fA-F]+)`)
	reMaxClock = regexp.MustCompile(`(?i)MaxClockSpeed\s*[:=]\s*(\d+)`)
)

const (
	subProcessor    = "SUB_PROCESSOR"
	procThrottleMin = "PROCTHROTTLEMIN"
	procThrottleMax = "PROCTHROTTLEMAX"
)

// schemes returns name->GUID for all power schemes.
func (winProvider) schemes() (map[string]string, error) {
	out, err := powercfg("/list")
	if err != nil {
		return nil, fmt.Errorf("powercfg /list: %w", err)
	}
	m := map[string]string{}
	for _, mm := range reScheme.FindAllStringSubmatch(out, -1) {
		m[strings.TrimSpace(mm[2])] = mm[1]
	}
	if len(m) == 0 {
		return nil, errors.New("cpufreq: no power schemes found")
	}
	return m, nil
}

func activeScheme() (guid, name string) {
	out, err := powercfg("/getactivescheme")
	if err != nil {
		return "", ""
	}
	if mm := reScheme.FindStringSubmatch(out); mm != nil {
		return mm[1], mm[2]
	}
	return "", strings.TrimSpace(out)
}

func queryThrottle() (minPct, maxPct int64) {
	out, err := powercfg("/query", "SCHEME_CURRENT", subProcessor)
	if err != nil {
		return -1, -1
	}
	minPct, maxPct = -1, -1
	var curGUID string
	for _, line := range strings.Split(out, "\n") {
		if mm := reSetting.FindStringSubmatch(line); mm != nil {
			curGUID = strings.ToLower(mm[1])
		}
		mm := reACValue.FindStringSubmatch(line)
		if mm == nil {
			continue
		}
		v, _ := strconv.ParseInt(mm[1], 16, 64)
		switch curGUID {
		case throttleMinGUID:
			minPct = v
		case throttleMaxGUID:
			maxPct = v
		}
	}
	return minPct, maxPct
}

// GUIDs of the PROCTHROTTLEMIN/MAX processor power settings.
const (
	throttleMinGUID = "bc5038f7-23e0-4960-96da-33abaf5935ec"
	throttleMaxGUID = "893dee8e-2bef-41e0-89c6-b55d0929964c"
)

func (winProvider) Policies() ([]Policy, error) {
	schemes, err := winProvider{}.schemes()
	if err != nil {
		return nil, err
	}
	_, name := activeScheme()
	minPct, maxPct := queryThrottle()
	names := make([]string, 0, len(schemes))
	for n := range schemes {
		names = append(names, n)
	}
	// HardwareMax in MHz when WMI exposes MaxClockSpeed.
	hwMax := int64(100)
	if out, err := exec.Command("powershell", "-NoProfile", "-Command",
		"(Get-CimInstance Win32_Processor | Select-Object -First 1).MaxClockSpeed").Output(); err == nil {
		if mm := reMaxClock.FindStringSubmatch(strings.TrimSpace(string(out))); mm != nil {
			if v, err := strconv.ParseInt(mm[1], 10, 64); err == nil && v > 0 {
				hwMax = v // informative only; limits stay in percent
			}
		}
	}
	return []Policy{{
		CPU:         0,
		Related:     []int{0},
		Unit:        UnitPercent,
		Driver:      "powercfg",
		Governor:    name,
		Governors:   names,
		Min:         minPct,
		Max:         maxPct,
		Cur:         -1,
		HardwareMin: 0,
		HardwareMax: hwMax,
		Writable:    true,
	}}, nil
}

// POL-R14, LIM-R07
func (winProvider) Apply(cpu int, req Request) error {
	if cpu > 0 {
		return fmt.Errorf("cpu%d: windows applies throttling system-wide", cpu)
	}
	if req.Governor != nil {
		schemes, err := winProvider{}.schemes()
		if err != nil {
			return err
		}
		guid, ok := schemes[*req.Governor]
		if !ok {
			return fmt.Errorf("unknown power scheme %q", *req.Governor)
		}
		if out, err := powercfg("/setactive", guid); err != nil {
			return fmt.Errorf("setactive: %w: %s", err, strings.TrimSpace(out))
		}
	}
	setIndex := func(alias string, v int64) error {
		for _, mode := range []string{"ac", "dc"} {
			out, err := powercfg("/set"+mode+"valueindex", "SCHEME_CURRENT", subProcessor, alias,
				strconv.FormatInt(v, 10))
			if err != nil {
				return fmt.Errorf("%s %s: %w: %s", alias, mode, err, strings.TrimSpace(out))
			}
		}
		return nil
	}
	if req.Min != nil {
		if err := setIndex(procThrottleMin, Clamp(*req.Min, 0, 100)); err != nil {
			return err
		}
	}
	if req.Max != nil {
		if err := setIndex(procThrottleMax, Clamp(*req.Max, 5, 100)); err != nil {
			return err
		}
	}
	out, err := powercfg("/setactive", "SCHEME_CURRENT")
	if err != nil {
		return fmt.Errorf("setactive: %w: %s", err, strings.TrimSpace(out))
	}
	return nil
}
