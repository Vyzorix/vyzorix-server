package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

//nolint:gocyclo // the load generator keeps its flags and loop in one place.
func main() {
	base := flag.String("base", "ws://127.0.0.1:3000", "ws base")
	idfile := flag.String("ids", "/tmp/vyz_devices_50k.txt", "device id file")
	n := flag.Int("n", 50000, "number of devices")
	hold := flag.Duration("hold", 30*time.Second, "hold connections open")
	interval := flag.Duration("interval", 0, "send telemetry every interval while holding (0 = one frame)")
	ramp := flag.Int("ramp", 0, "max new connections per second (0 = unlimited)")
	noread := flag.Bool("noread", false, "do not spawn a reader goroutine per connection")
	local := flag.String("local", "", "local source IP (needed above ~64k connections)")
	flag.Parse()

	raw, err := os.ReadFile(*idfile)
	if err != nil {
		panic(err)
	}
	ids := strings.Fields(string(raw))
	if *n > 0 && *n < len(ids) {
		ids = ids[:*n]
	}

	var connected, sent, errs int64
	var wg sync.WaitGroup

	dialer := websocket.Dialer{
		HandshakeTimeout: 25 * time.Second,
		ReadBufferSize:   4096,
		WriteBufferSize:  4096,
	}
	if *local != "" {
		ip := net.ParseIP(*local)
		dialer.NetDial = func(network, addr string) (net.Conn, error) {
			d := net.Dialer{LocalAddr: &net.TCPAddr{IP: ip}, Timeout: 25 * time.Second}
			return d.Dial(network, addr)
		}
	}

	// Pace connection establishment so a 100k burst does not fill the kernel
	// accept queue and make health/metrics scrapes unreachable.
	var pace <-chan time.Time
	batch := 1
	if *ramp > 0 {
		batch = *ramp / 10
		if batch < 1 {
			batch = 1
		}
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		pace = ticker.C
	}

	for i, id := range ids {
		if pace != nil && i > 0 && i%batch == 0 {
			<-pace
		}
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			var c *websocket.Conn
			var err error
			for attempt := 0; attempt < 4; attempt++ {
				c, _, err = dialer.Dial(*base+"/v1/device/"+id+"/stream", nil)
				if err == nil {
					break
				}
				time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
			}
			if err != nil {
				atomic.AddInt64(&errs, 1)
				return
			}
			defer func() { _ = c.Close() }()
			atomic.AddInt64(&connected, 1)

			frame, marshalErr := json.Marshal(map[string]any{
				"type": "telemetry", "deviceId": id, "timestamp": time.Now().UnixMilli(),
				"cpuPercent": 10, "memoryPercent": 20, "batteryLevel": 80, "thermalTemp": 35,
				"networkRxBps": 1000, "networkTxBps": 1000,
			})
			if marshalErr != nil {
				atomic.AddInt64(&errs, 1)
				return
			}
			if err := c.WriteMessage(websocket.TextMessage, frame); err != nil {
				atomic.AddInt64(&errs, 1)
				return
			}
			atomic.AddInt64(&sent, 1)

			if !*noread {
				go func() {
					for {
						if _, _, rerr := c.ReadMessage(); rerr != nil {
							return
						}
					}
				}()
			}

			if *interval > 0 {
				ticker := time.NewTicker(*interval)
				deadline := time.Now().Add(*hold)
				for time.Now().Before(deadline) {
					<-ticker.C
					if werr := c.WriteMessage(websocket.TextMessage, frame); werr != nil {
						atomic.AddInt64(&errs, 1)
						return
					}
					atomic.AddInt64(&sent, 1)
				}
				ticker.Stop()
			} else {
				time.Sleep(*hold)
			}
		}(id)
	}

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	tick := time.NewTicker(5 * time.Second)
	for {
		select {
		case <-done:
			fmt.Printf("FINAL connected=%d sent=%d errors=%d\n",
				atomic.LoadInt64(&connected), atomic.LoadInt64(&sent), atomic.LoadInt64(&errs))
			return
		case <-tick.C:
			fmt.Printf("connected=%d sent=%d errors=%d\n",
				atomic.LoadInt64(&connected), atomic.LoadInt64(&sent), atomic.LoadInt64(&errs))
		}
	}
}
