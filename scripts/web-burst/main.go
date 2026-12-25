// Independent HTTP client for a synchronized start against the isolated Docker gateway.
package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"sort"
	"strconv"
	"time"
)

type sample struct {
	endpoint int
	first    bool
	status   int
	elapsed  time.Duration
}

func main() {
	if os.Getenv("QA_LOCAL_BURST") != "1" || (len(os.Args) != 2 && len(os.Args) != 3) {
		panic("use scripts/web-burst.sh")
	}
	users, err := strconv.Atoi(os.Args[1])
	if err != nil || (users != 250 && users != 500) {
		panic("expected 250 or 500 users")
	}
	duration, ramp := 30*time.Second, time.Duration(0)
	if len(os.Args) == 3 {
		if os.Args[2] != "ramp" {
			panic("expected ramp")
		}
		duration = 90 * time.Second
		ramp = 30 * time.Second
	}
	fmt.Println("shoppers", users, "duration", duration, "ramp", ramp)
	paths := []string{"/", "/products?availability=in-stock", "/products/blue-tote", "/api/v1/search?q=blue&limit=24", "/api/v1/products"}
	start := make(chan struct{})
	events := make(chan sample, users)
	var started, end time.Time
	for i := 0; i < users; i++ {
		go func() {
			c := http.Client{
				Transport:     &http.Transport{IdleConnTimeout: 5 * time.Second},
				Timeout:       10 * time.Second,
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			}
			defer c.CloseIdleConnections()
			<-start
			if ramp > 0 {
				time.Sleep(time.Until(started.Add(ramp * time.Duration(i) / time.Duration(users))))
			}
			for n := i; time.Now().Before(end); n++ {
				idx := n % len(paths)
				t := time.Now()
				resp, err := c.Get("http://gateway:8080" + paths[idx])
				status := 0
				if err == nil {
					size, err := io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
					if err == nil && size > 0 {
						status = resp.StatusCode
					}
				}
				events <- sample{idx, n == i, status, time.Since(t)}

				time.Sleep(time.Second + time.Duration(rand.IntN(501))*time.Millisecond)
			}
			events <- sample{endpoint: -1}
		}()
	}
	started = time.Now()
	end = started.Add(duration)
	close(start)
	times := make([][]time.Duration, len(paths))
	first := []time.Duration{}
	errors := map[int]int{}
	for done := 0; done < users; {
		v := <-events
		if v.endpoint < 0 {
			done++
			continue
		}
		if v.status != 200 {
			errors[v.status]++
		}
		times[v.endpoint] = append(times[v.endpoint], v.elapsed)
		if v.first {
			first = append(first, v.elapsed)
		}
	}
	fmt.Println("errors", errors)
	failed := len(errors) != 0 || len(first) != users
	for i, v := range append(times, first) {
		sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
		p := func(n int) int64 { return v[(len(v)*n-1)/100].Milliseconds() }
		if len(v) == 0 {
			fmt.Println("missing samples", i)
			failed = true
			continue
		}
		path := "first-wave"
		if ramp > 0 {
			path = "first-requests"
		}
		if i < len(paths) {
			path = paths[i]
		}
		if p(95) >= 500 || p(99) >= 1000 {
			failed = true
		}
		fmt.Println(path, len(v), "p50", p(50), "p95", p(95), "p99", p(99))
	}
	if failed {
		os.Exit(1)
	}
}
