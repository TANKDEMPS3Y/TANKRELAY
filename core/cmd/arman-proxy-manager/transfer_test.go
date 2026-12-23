package main

import (
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
	netproxy "golang.org/x/net/proxy"
)

// Measure a new SOCKS5 connection through the already connected country, up
// to receipt of its two-byte marker. Both ends are local; this isolates the
// relay path from Internet latency, authentication and upstream discovery.
func BenchmarkCountryResponse(b *testing.B) {
	fixture := newHTTP2CountryFixture(b, "DE")
	roots := x509.NewCertPool()
	roots.AddCert(fixture.server.Certificate())
	proxy.SetUpstreamRoots(roots)
	defer proxy.SetUpstreamRoots(nil)
	controller, listener := startFixtureCountry(b, fixture)
	defer controller.Close()
	defer listener.Close()
	go proxy.ServeSOCKS(listener, countrySOCKS(controller, config.Default()))
	dialer, err := netproxy.SOCKS5("tcp", listener.Addr().String(), nil, &net.Dialer{Timeout: 5 * time.Second})
	if err != nil {
		b.Fatal(err)
	}
	latencies := make([]time.Duration, b.N)
	var marker [2]byte
	b.ResetTimer()
	for i := range latencies {
		start := time.Now()
		conn, err := dialer.Dial("tcp", "probe.invalid:80")
		if err != nil {
			b.Fatal(err)
		}
		_ = conn.SetReadDeadline(start.Add(5 * time.Second))
		_, err = io.ReadFull(conn, marker[:])
		latencies[i] = time.Since(start)
		_ = conn.Close()
		if err != nil || string(marker[:]) != fixture.code {
			b.Fatalf("country response: %q, err=%v", marker, err)
		}
	}
	b.StopTimer()
	slices.Sort(latencies)
	for _, percentile := range []int{50, 95} {
		rank := (len(latencies)*percentile + 99) / 100
		b.ReportMetric(float64(latencies[rank-1])/float64(time.Microsecond), fmt.Sprintf("us/p%d", percentile))
	}
}

// Each sample transfers four independent streams over a real loopback SOCKS5
// listener, TLS and HTTP/2. Upload timing includes receipt at the server.
func BenchmarkCountryTransfer(b *testing.B) {
	const streams, size = 4, 4 << 20
	data := make([]byte, size)
	for _, direction := range []string{"download", "upload"} {
		for _, sessions := range []int{1, 2} {
			mode := "adaptive"
			if sessions > 1 {
				mode = fmt.Sprintf("fixed-%d", sessions)
			}
			b.Run(direction+"/"+mode, func(b *testing.B) {
				upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != "CONNECT" || r.Host != "transfer.invalid:443" || r.ProtoMajor != 2 {
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					w.WriteHeader(http.StatusOK)
					w.(http.Flusher).Flush()
					if direction == "download" {
						_, _ = w.Write(data)
					} else if _, err := io.CopyN(io.Discard, r.Body, size); err == nil {
						_, _ = w.Write([]byte{1})
					}
				}))
				upstream.EnableHTTP2 = true
				upstream.StartTLS()
				defer upstream.Close()
				roots := x509.NewCertPool()
				roots.AddCert(upstream.Certificate())
				proxy.SetUpstreamRoots(roots)
				defer proxy.SetUpstreamRoots(nil)
				fixture := &countryFixture{server: upstream, code: "DE", token: "fixture"}
				controller, listener := startFixtureSessions(b, fixture, sessions)
				defer controller.Close()
				defer listener.Close()
				go proxy.ServeSOCKS(listener, countrySOCKS(controller, config.Default()))
				dialer, err := netproxy.SOCKS5("tcp", listener.Addr().String(), nil, &net.Dialer{Timeout: 5 * time.Second})
				if err != nil {
					b.Fatal(err)
				}
				b.SetBytes(streams * size)
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					var wg sync.WaitGroup
					for range streams {
						wg.Go(func() {
							conn, err := dialer.Dial("tcp", "transfer.invalid:443")
							if err != nil {
								b.Error(err)
								return
							}
							defer conn.Close()
							_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
							if direction == "download" {
								_, err = io.CopyN(io.Discard, conn, size)
							} else if _, err = conn.Write(data); err == nil {
								_, err = io.CopyN(io.Discard, conn, 1)
							}
							if err != nil {
								b.Error(err)
							}
						})
					}
					wg.Wait()
				}
				b.StopTimer()
			})
		}
	}
}
