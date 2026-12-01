package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	target := flag.String("target", "http://127.0.0.1:8080", "Rasad base URL")
	requests := flag.Int("requests", 500, "total requests")
	concurrency := flag.Int("concurrency", 25, "workers")
	flag.Parse()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Timeout: 10 * time.Second, Jar: jar}
	login, _ := json.Marshal(map[string]string{"role": "operator"})
	response, err := client.Post(*target+"/api/auth/demo", "application/json", bytes.NewReader(login))
	if err != nil || response.StatusCode != 200 {
		fmt.Fprintln(os.Stderr, "login failed", err)
		os.Exit(2)
	}
	response.Body.Close()

	jobs := make(chan int)
	latencies := make([]time.Duration, 0, *requests)
	var mu sync.Mutex
	var failures atomic.Int64
	started := time.Now()
	var workers sync.WaitGroup
	for worker := 0; worker < *concurrency; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range jobs {
				body := bytes.NewBufferString(`{"agent_id":"nizam","capability":"chat","max_cost_sar_per_1k":4}`)
				begin := time.Now()
				result, err := client.Post(*target+"/api/v1/routes", "application/json", body)
				latency := time.Since(begin)
				if err != nil || result.StatusCode != 200 {
					failures.Add(1)
				}
				if result != nil {
					result.Body.Close()
				}
				mu.Lock()
				latencies = append(latencies, latency)
				mu.Unlock()
			}
		}()
	}
	for index := 0; index < *requests; index++ {
		jobs <- index
	}
	close(jobs)
	workers.Wait()
	elapsed := time.Since(started)
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	percentile := func(p float64) float64 {
		if len(latencies) == 0 {
			return 0
		}
		index := int(float64(len(latencies)-1) * p)
		return float64(latencies[index].Microseconds()) / 1000
	}
	output := map[string]any{"requests": *requests, "concurrency": *concurrency, "failures": failures.Load(), "throughput_rps": float64(*requests) / elapsed.Seconds(), "p50_ms": percentile(.50), "p95_ms": percentile(.95), "p99_ms": percentile(.99), "elapsed_seconds": elapsed.Seconds()}
	_ = json.NewEncoder(os.Stdout).Encode(output)
	if failures.Load() > 0 {
		os.Exit(1)
	}
}
