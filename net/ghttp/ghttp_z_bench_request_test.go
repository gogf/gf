// Benchmarks for the request string handling paths.
package ghttp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const benchRawQuery = "name=john&tags=a&tags=b&tags=c&age=18&email=john%40example.com&remark=hello%20world"

func BenchmarkParseRepeatedQueryValues(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := parseRepeatedQueryValues(benchRawQuery)
		if len(m) == 0 {
			b.Fatal("no repeated values parsed")
		}
	}
}

// benchRepeatedQueryString returns a query string with `numKeys` plain keys. If `earlyDuplicate`
// is true, the second key repeats the first one; otherwise all the keys are distinct.
func benchRepeatedQueryString(numKeys int, earlyDuplicate bool) string {
	var b strings.Builder
	for i := 0; i < numKeys; i++ {
		if i > 0 {
			b.WriteByte('&')
		}
		if earlyDuplicate && i == 1 {
			b.WriteString("k0=v0b")
			continue
		}
		fmt.Fprintf(&b, "k%d=v%d", i, i)
	}
	return b.String()
}

func BenchmarkHasRepeatedQueryKey(b *testing.B) {
	for _, tt := range []struct {
		name           string
		numKeys        int
		earlyDuplicate bool
	}{
		{"128_distinct", 128, false},
		{"128_early_duplicate", 128, true},
		{"1024_distinct", 1024, false},
		{"1024_early_duplicate", 1024, true},
	} {
		b.Run(tt.name, func(b *testing.B) {
			raw := benchRepeatedQueryString(tt.numKeys, tt.earlyDuplicate)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if hasRepeatedQueryKey(raw) != tt.earlyDuplicate {
					b.Fatal("unexpected result")
				}
			}
		})
	}
}

func BenchmarkGetClientIp(b *testing.B) {
	r := &Request{Request: httptest.NewRequest(http.MethodGet, "/", nil)}
	r.Header.Set(HeaderXForwardedFor, "203.0.113.7, 198.51.100.1, 192.0.2.9")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.clientIp = ""
		if ip := r.GetClientIp(); ip != "203.0.113.7" {
			b.Fatalf("unexpected ip: %s", ip)
		}
	}
}
