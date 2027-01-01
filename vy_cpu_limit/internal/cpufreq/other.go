//go:build !linux && !windows

package cpufreq

// unsupportedProvider is the fallback for platforms without a CPU
// frequency backend (e.g. macOS, where Apple does not expose cpufreq).
type unsupportedProvider struct{}

func newProvider() Provider { return unsupportedProvider{} }

func (unsupportedProvider) Policies() ([]Policy, error) { return nil, ErrUnsupported }
func (unsupportedProvider) Apply(int, Request) error    { return ErrUnsupported }
