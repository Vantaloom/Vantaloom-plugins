// Package mirrors tells which of several servers with the same file answers soonest.
package mirrors

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	sampleBytes = 64 << 10
	// sampleTime is how long a server has to deliver its sample. Once one has, the others get twice as long as it took.
	sampleTime = 3 * time.Second
	leastWait  = 400 * time.Millisecond
	// measuredFor is how long a measurement counts.
	measuredFor = 10 * time.Minute

	noAnswer = time.Hour
)

// Ranking remembers how fast each server was, so that a batch of files is measured once. The zero value is ready.
type Ranking struct {
	mu      sync.Mutex
	servers map[string]measured
}

type measured struct {
	took time.Duration
	at   time.Time
}

// Order puts the fastest server first. Those that gave no sample come last, in the order given: some refuse to send a
// part of a file but do send all of it.
func (r *Ranking) Order(ctx context.Context, client *http.Client, urls []string) []string {
	if len(urls) < 2 {
		return urls
	}
	key := server
	if shareServer(urls) {
		key = directory
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var unknown []string
	for _, u := range urls {
		if m, ok := r.servers[key(u)]; !ok || time.Since(m.at) > measuredFor {
			unknown = append(unknown, u)
		}
	}
	if len(unknown) > 0 {
		if r.servers == nil {
			r.servers = map[string]measured{}
		}
		now := time.Now()
		for i, took := range measure(ctx, client, unknown) {
			r.servers[key(unknown[i])] = measured{took, now}
		}
	}
	ordered := slices.Clone(urls)
	slices.SortStableFunc(ordered, func(a, b string) int { return int(r.servers[key(a)].took - r.servers[key(b)].took) })
	return ordered
}

func server(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Scheme + "://" + u.Host
	}
	return raw
}

func directory(raw string) string { return raw[:strings.LastIndexByte(raw, '/')+1] }

func shareServer(urls []string) bool {
	seen := map[string]bool{}
	for _, u := range urls {
		if seen[server(u)] {
			return true
		}
		seen[server(u)] = true
	}
	return false
}

func measure(ctx context.Context, client *http.Client, urls []string) []time.Duration {
	ctx, cancel := context.WithTimeout(ctx, sampleTime)
	defer cancel()
	took := make([]time.Duration, len(urls))
	started := time.Now()
	var once sync.Once
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Go(func() {
			took[i] = noAnswer
			if sample(ctx, client, u) {
				took[i] = time.Since(started)
				once.Do(func() { time.AfterFunc(max(took[i], leastWait), cancel) })
			}
		})
	}
	wg.Wait()
	return took
}

func sample(ctx context.Context, client *http.Client, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Range", "bytes=0-65535")
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusPartialContent && res.StatusCode != http.StatusOK {
		return false
	}
	n, err := io.CopyN(io.Discard, res.Body, sampleBytes)
	return n == sampleBytes || (err == io.EOF && n > 0 && n == res.ContentLength)
}
