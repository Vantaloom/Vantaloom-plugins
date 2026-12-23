package mirrors

import (
	"net/url"
	"slices"
	"strings"
)

// Failures collects why the sources of a file failed: the reason of the last one alone would mislead. The zero value is
// ready.
type Failures struct {
	reasons []string
	hosts   [][]string // for each reason, who gave it
	errs    []error
}

func (f *Failures) Add(link string, err error) {
	reason := err.Error()
	if remote, ok := err.(interface{ Message() string }); ok { // a Connect error, without its code
		reason = remote.Message()
	}
	host := ""
	if u, parseErr := url.Parse(link); parseErr == nil {
		host = u.Host
	}
	f.errs = append(f.errs, err)
	i := slices.Index(f.reasons, reason)
	if i < 0 {
		i = len(f.reasons)
		f.reasons, f.hosts = append(f.reasons, reason), append(f.hosts, nil)
	}
	if host != "" && !slices.Contains(f.hosts[i], host) {
		f.hosts[i] = append(f.hosts[i], host)
	}
}

// Err is nil when nothing failed. What sources have in common is said once.
func (f *Failures) Err() error {
	if len(f.errs) == 0 {
		return nil
	}
	return &failed{f}
}

type failed struct{ *Failures }

func (f *failed) Unwrap() []error { return f.errs }

func (f *failed) Error() string {
	if len(f.reasons) == 1 {
		return f.reasons[0]
	}
	parts := make([]string, len(f.reasons))
	for i, reason := range f.reasons {
		parts[i] = reason
		if hosts := f.hosts[i]; len(hosts) > 1 || len(hosts) == 1 && !strings.Contains(reason, hosts[0]) {
			parts[i] = strings.Join(hosts, "、") + "：" + reason
		}
	}
	return strings.Join(parts, "；")
}
