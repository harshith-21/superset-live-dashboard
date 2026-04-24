package main

import (
	"context"
	"flag"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/acceldata-demo/upi-datagen/internal/generator"
	"github.com/acceldata-demo/upi-datagen/internal/producer"
	"github.com/acceldata-demo/upi-datagen/internal/rate"
)

func main() {
	brokers := flag.String("brokers", "localhost:9092", "comma-separated Kafka bootstrap brokers")
	topic := flag.String("topic", "upi_txns", "Kafka topic to produce into")
	mode := flag.String("mode", "diurnal", "rate mode: diurnal | peak-sustained | constant")
	peakTPS := flag.Float64("peak-tps", 30000, "peak TPS (used by diurnal & peak-sustained)")
	avgTPS := flag.Float64("avg-tps", 8500, "average TPS (used by constant; ignored otherwise)")
	jitterPct := flag.Float64("jitter-pct", 10, "per-second random jitter, percent (e.g. 10 = +/-10%)")
	workers := flag.Int("workers", runtime.NumCPU()*2, "number of producer goroutines")
	userPool := flag.Int("user-pool-size", 100000, "number of synthetic UPI users")
	merchantPool := flag.Int("merchant-pool-size", 20000, "number of synthetic merchants")
	duration := flag.Duration("duration", 0, "run duration (0 = run forever)")
	seed := flag.Int64("seed", time.Now().UnixNano(), "base PRNG seed")

	saslEnabled := flag.Bool("sasl", false, "enable SASL/GSSAPI (Kerberos) auth")
	tlsEnabled := flag.Bool("tls", false, "enable TLS transport (SASL_SSL)")
	krbService := flag.String("kerberos-service", "kafka", "Kerberos service name")
	krbRealm := flag.String("kerberos-realm", "ODP.INTERNAL", "Kerberos realm")
	krbPrincipal := flag.String("kerberos-principal", "datagen", "Kerberos principal (username part)")
	krbKeyTab := flag.String("kerberos-keytab", "/etc/security/keytabs/datagen.keytab", "path to keytab")
	krbConfig := flag.String("kerberos-config", "/etc/krb5.conf", "path to krb5.conf")

	flag.Parse()

	m := rate.Mode(*mode)
	switch m {
	case rate.ModeDiurnal, rate.ModePeakSustained, rate.ModeConstant:
	default:
		log.Fatalf("invalid -mode %q (want: diurnal | peak-sustained | constant)", *mode)
	}

	log.Printf("upi-datagen starting: mode=%s peak_tps=%.0f avg_tps=%.0f jitter=%.0f%% workers=%d users=%d merchants=%d",
		*mode, *peakTPS, *avgTPS, *jitterPct, *workers, *userPool, *merchantPool)

	buildRand := rand.New(rand.NewSource(*seed))
	pools := generator.BuildPools(buildRand, *userPool, *merchantPool)
	gen := generator.New(pools)
	ctrl := rate.New(m, *peakTPS, *avgTPS, *jitterPct, *seed^0xA5A5)

	prodCfg := producer.Config{
		Brokers:             strings.Split(*brokers, ","),
		Topic:               *topic,
		SASLEnabled:         *saslEnabled,
		TLSEnabled:          *tlsEnabled,
		KerberosServiceName: *krbService,
		KerberosRealm:       *krbRealm,
		KerberosPrincipal:   *krbPrincipal,
		KerberosKeyTabPath:  *krbKeyTab,
		KerberosConfigPath:  *krbConfig,
	}
	prod, err := producer.New(prodCfg)
	if err != nil {
		log.Fatalf("producer init: %v", err)
	}
	defer func() {
		if err := prod.Close(); err != nil {
			log.Printf("producer close: %v", err)
		}
	}()

	rootCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if *duration > 0 {
		go func() {
			time.Sleep(*duration)
			log.Printf("duration %s elapsed, shutting down", *duration)
			cancel()
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		s := <-sigCh
		log.Printf("signal %s received, shutting down", s)
		cancel()
	}()

	// Stats reporter: prints sent / failed / in-flight TPS every 5s.
	go reportStats(rootCtx, prod)

	var wg sync.WaitGroup
	for i := 0; i < *workers; i++ {
		wg.Add(1)
		go runWorker(rootCtx, &wg, i, *workers, gen, ctrl, prod, *seed+int64(i))
	}
	wg.Wait()
	log.Printf("final totals: sent=%d failed=%d", prod.Sent(), prod.Failed())
}

// runWorker paces itself to (targetTPS / numWorkers) msgs/sec using a 10ms
// tick. Each tick it computes how many messages *should* have been sent
// during that slice, emits that many (with a fractional-probability extra for
// smooth non-integer rates), then waits for the next tick.
func runWorker(ctx context.Context, wg *sync.WaitGroup, id, total int, gen *generator.Generator, ctrl *rate.Controller, prod *producer.Producer, seed int64) {
	defer wg.Done()

	r := rand.New(rand.NewSource(seed))
	const tick = 10 * time.Millisecond
	ticker := time.NewTicker(tick)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			tps := ctrl.Current(now) / float64(total)
			// How many msgs this worker should emit during this tick slice.
			perTick := tps * tick.Seconds()
			whole := int(perTick)
			if r.Float64() < (perTick - float64(whole)) {
				whole++
			}
			for i := 0; i < whole; i++ {
				txn := gen.Next(r, time.Now())
				payload, err := generator.Marshal(txn)
				if err != nil {
					// Shouldn't happen for this struct; bail loudly if it does.
					log.Printf("worker %d marshal: %v", id, err)
					continue
				}
				prod.Send(txn.FromVPA, payload)
			}
		}
	}
}

func reportStats(ctx context.Context, prod *producer.Producer) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var lastSent, lastFailed uint64
	lastTime := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case t := <-ticker.C:
			sent := prod.Sent()
			failed := prod.Failed()
			dt := t.Sub(lastTime).Seconds()
			tps := float64(sent-lastSent) / dt
			ftps := float64(failed-lastFailed) / dt
			log.Printf("stats: sent=%d (+%.0f/s) failed=%d (+%.1f/s)", sent, tps, failed, ftps)
			lastSent, lastFailed, lastTime = sent, failed, t
		}
	}
}
