// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file defines the download mirror presets and the connectivity probing
// used by the interactive `gf doc` wizard.

package cmd

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
)

const (
	// docMirrorProbeTimeout bounds one mirror connectivity probe.
	docMirrorProbeTimeout = 4 * time.Second
	// docMirrorUserAgent is sent by connectivity probes.
	docMirrorUserAgent = "gf-cli"
)

// DocMirror describes one download mirror prefix for GitHub archives.
type DocMirror struct {
	// Name is the display name shown in the wizard.
	Name string
	// Prefix is prepended to the GitHub archive URL, empty for the official source.
	Prefix string
	// Official marks the GitHub official source.
	Official bool
}

// DocMirrorProbe is the connectivity probe result of one mirror.
type DocMirrorProbe struct {
	// DocMirror is the probed mirror.
	DocMirror
	// Reachable reports whether the mirror served the archive URL successfully.
	Reachable bool
	// Latency is the time to receive response headers.
	Latency time.Duration
	// Status is the final HTTP status code, zero on transport errors.
	Status int
	// Err is the probe failure reason, nil when reachable.
	Err error
}

// builtinDocMirrors is the probe list of known GitHub archive mirrors. Entries
// are probed before being shown; stale entries are kept because availability
// differs by region and changes over time.
var builtinDocMirrors = []DocMirror{
	{Name: "GitHub official", Official: true},
	{Name: "gh-proxy.com", Prefix: "https://gh-proxy.com/"},
	{Name: "ghfast.top", Prefix: "https://ghfast.top/"},
	{Name: "gh-proxy.org", Prefix: "https://gh-proxy.org/"},
	{Name: "gh.monlor.com", Prefix: "https://gh.monlor.com/"},
	{Name: "ghproxy.imciel.com", Prefix: "https://ghproxy.imciel.com/"},
	{Name: "ghproxy.cn", Prefix: "https://ghproxy.cn/"},
	{Name: "cors.isteed.cc", Prefix: "https://cors.isteed.cc/"},
	{Name: "ghproxy.net", Prefix: "https://ghproxy.net/"},
	{Name: "mirror.ghproxy.com", Prefix: "https://mirror.ghproxy.com/"},
	{Name: "hub.gitmirror.com", Prefix: "https://hub.gitmirror.com/"},
	{Name: "ghproxy.homeboyc.cn", Prefix: "https://ghproxy.homeboyc.cn/"},
	{Name: "github.akams.cn", Prefix: "https://github.akams.cn/"},
}

var (
	// docMirrorHTTPClient is replaceable for tests.
	docMirrorHTTPClient = &http.Client{Timeout: docMirrorProbeTimeout}
)

// normalizeDocProxy validates and normalizes a user supplied proxy prefix. An
// empty value means direct GitHub access.
func normalizeDocProxy(raw string) (string, error) {
	proxy := strings.TrimSpace(raw)
	if proxy == "" {
		return "", nil
	}
	if !strings.HasPrefix(proxy, "http://") && !strings.HasPrefix(proxy, "https://") {
		return "", gerror.Newf(
			`invalid proxy %q, it must start with http:// or https://`, raw,
		)
	}
	if !strings.HasSuffix(proxy, "/") {
		proxy += "/"
	}
	return proxy, nil
}

// docMirrorURL builds the download URL of one mirror.
func docMirrorURL(archiveURL, prefix string) string {
	if prefix == "" {
		return archiveURL
	}
	return prefix + archiveURL
}

// probeDocMirrors probes all mirrors concurrently against the real archive
// URL, then sorts the results by preference.
func probeDocMirrors(
	ctx context.Context, archiveURL string, mirrors []DocMirror,
) []DocMirrorProbe {
	probes := make([]DocMirrorProbe, len(mirrors))
	var waitGroup sync.WaitGroup
	for index, mirror := range mirrors {
		waitGroup.Add(1)
		go func(index int, mirror DocMirror) {
			defer waitGroup.Done()
			probes[index] = probeDocMirror(ctx, archiveURL, mirror)
		}(index, mirror)
	}
	waitGroup.Wait()
	sortDocMirrorProbes(probes)
	return probes
}

// probeDocMirror probes one mirror. HEAD is tried first; some mirrors reject
// HEAD with 403/405, so a GET is attempted and its body closed immediately.
func probeDocMirror(ctx context.Context, archiveURL string, mirror DocMirror) DocMirrorProbe {
	var (
		probe  = DocMirrorProbe{DocMirror: mirror}
		target = docMirrorURL(archiveURL, mirror.Prefix)
		start  = time.Now()
	)
	status, err := docProbeRequest(ctx, http.MethodHead, target)
	if err != nil || status < http.StatusOK || status >= http.StatusBadRequest {
		status, err = docProbeRequest(ctx, http.MethodGet, target)
	}
	probe.Latency = time.Since(start)
	probe.Status = status
	if err != nil {
		probe.Err = err
		return probe
	}
	probe.Reachable = status >= http.StatusOK && status < http.StatusBadRequest
	if !probe.Reachable {
		probe.Err = gerror.Newf("unexpected HTTP status %d", status)
	}
	return probe
}

// docProbeRequest sends one probe request and returns its final status code
// without reading the response body.
func docProbeRequest(ctx context.Context, method, target string) (status int, err error) {
	requestCtx, cancel := context.WithTimeout(ctx, docMirrorProbeTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(requestCtx, method, target, nil)
	if err != nil {
		return 0, gerror.Wrapf(err, "create %s probe request", method)
	}
	request.Header.Set("User-Agent", docMirrorUserAgent)
	response, err := docMirrorHTTPClient.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	return response.StatusCode, nil
}

// sortDocMirrorProbes orders reachable mirrors first, keeps the official entry
// ahead of mirrors, and sorts the rest by latency. Unreachable entries are last.
func sortDocMirrorProbes(probes []DocMirrorProbe) {
	sort.SliceStable(probes, func(i, j int) bool {
		left, right := probes[i], probes[j]
		if left.Reachable != right.Reachable {
			return left.Reachable
		}
		if left.Official != right.Official {
			return left.Official
		}
		if left.Reachable {
			return left.Latency < right.Latency
		}
		return false
	})
}

// reachableDocMirrors returns the probes that passed the connectivity check.
func reachableDocMirrors(probes []DocMirrorProbe) []DocMirrorProbe {
	reachable := make([]DocMirrorProbe, 0, len(probes))
	for _, probe := range probes {
		if probe.Reachable {
			reachable = append(reachable, probe)
		}
	}
	return reachable
}

// formatDocMirrorProbes renders the connectivity check summary.
func formatDocMirrorProbes(probes []DocMirrorProbe) string {
	var builder strings.Builder
	for _, probe := range probes {
		if probe.Reachable {
			builder.WriteString(fmt.Sprintf("  %-24s %.2fs\n", probe.Name, probe.Latency.Seconds()))
			continue
		}
		builder.WriteString(fmt.Sprintf(
			"  %-24s unreachable (%s)\n", probe.Name, docProbeFailure(probe),
		))
	}
	return builder.String()
}

// docProbeFailure describes why one mirror probe failed.
func docProbeFailure(probe DocMirrorProbe) string {
	if probe.Err == nil {
		return "unknown error"
	}
	if probe.Status != 0 {
		return fmt.Sprintf("HTTP %d", probe.Status)
	}
	return probe.Err.Error()
}

// docMirrorLabel returns the display name of a proxy prefix.
func docMirrorLabel(prefix string) string {
	if prefix == "" {
		return "GitHub official"
	}
	for _, mirror := range builtinDocMirrors {
		if mirror.Prefix == prefix {
			return mirror.Name
		}
	}
	return prefix
}
