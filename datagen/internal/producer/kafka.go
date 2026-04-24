// Package producer wraps a Sarama async producer with optional SASL/GSSAPI
// (Kerberos) auth. We pick Sarama over confluent-kafka-go because it's pure
// Go — CGO_ENABLED=0 is important for the static Linux/amd64 binary we ship.
package producer

import (
	"crypto/tls"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/IBM/sarama"
)

type Config struct {
	Brokers []string
	Topic   string

	// SASL / Kerberos. If SASLEnabled is false everything below is ignored.
	SASLEnabled        bool
	KerberosServiceName string
	KerberosRealm       string
	KerberosPrincipal   string
	KerberosKeyTabPath  string
	KerberosConfigPath  string

	// TLS over the wire. Most ODP Kerberised Kafka deployments use
	// SASL_PLAINTEXT internally; toggle this for SASL_SSL.
	TLSEnabled bool
}

type Producer struct {
	cfg      Config
	async    sarama.AsyncProducer
	sent     atomic.Uint64
	failed   atomic.Uint64
	stopCh   chan struct{}
	doneCh   chan struct{}
}

func New(cfg Config) (*Producer, error) {
	sc := sarama.NewConfig()
	sc.Version = sarama.V3_5_0_0
	sc.ClientID = "upi-datagen"
	sc.Producer.RequiredAcks = sarama.WaitForLocal
	sc.Producer.Compression = sarama.CompressionSnappy
	sc.Producer.Flush.Frequency = 20 * time.Millisecond
	sc.Producer.Flush.Messages = 1024
	sc.Producer.Return.Successes = false
	sc.Producer.Return.Errors = true
	sc.Net.MaxOpenRequests = 5
	sc.Net.DialTimeout = 10 * time.Second
	sc.Net.ReadTimeout = 10 * time.Second
	sc.Net.WriteTimeout = 10 * time.Second

	if cfg.TLSEnabled {
		sc.Net.TLS.Enable = true
		// InsecureSkipVerify left false — ODP ships a proper truststore; if
		// you need custom CAs, inject them via SSL_CERT_FILE at process level.
		sc.Net.TLS.Config = &tls.Config{MinVersion: tls.VersionTLS12}
	}

	if cfg.SASLEnabled {
		sc.Net.SASL.Enable = true
		sc.Net.SASL.Mechanism = sarama.SASLTypeGSSAPI
		sc.Net.SASL.GSSAPI.AuthType = sarama.KRB5_KEYTAB_AUTH
		sc.Net.SASL.GSSAPI.KeyTabPath = cfg.KerberosKeyTabPath
		sc.Net.SASL.GSSAPI.KerberosConfigPath = cfg.KerberosConfigPath
		sc.Net.SASL.GSSAPI.ServiceName = cfg.KerberosServiceName
		sc.Net.SASL.GSSAPI.Realm = cfg.KerberosRealm
		sc.Net.SASL.GSSAPI.Username = cfg.KerberosPrincipal
	}

	ap, err := sarama.NewAsyncProducer(cfg.Brokers, sc)
	if err != nil {
		return nil, fmt.Errorf("sarama async producer: %w", err)
	}

	p := &Producer{
		cfg:    cfg,
		async:  ap,
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	go p.drainErrors()
	return p, nil
}

func (p *Producer) drainErrors() {
	defer close(p.doneCh)
	for {
		select {
		case <-p.stopCh:
			return
		case err, ok := <-p.async.Errors():
			if !ok {
				return
			}
			p.failed.Add(1)
			// Log at most once per few thousand failures to avoid disk spam
			// during a transient broker blip. The atomic counter is the
			// source of truth for the stats reporter.
			if p.failed.Load()%5000 == 1 {
				log.Printf("producer error sample: %v", err.Err)
			}
		}
	}
}

// Send hands a payload off to the async producer. Partition key is the VPA
// of the sender so Pinot sees roughly uniform distribution across partitions
// while still preserving per-sender ordering if you ever need it.
func (p *Producer) Send(key string, value []byte) {
	p.async.Input() <- &sarama.ProducerMessage{
		Topic: p.cfg.Topic,
		Key:   sarama.StringEncoder(key),
		Value: sarama.ByteEncoder(value),
	}
	p.sent.Add(1)
}

func (p *Producer) Sent() uint64   { return p.sent.Load() }
func (p *Producer) Failed() uint64 { return p.failed.Load() }

func (p *Producer) Close() error {
	close(p.stopCh)
	err := p.async.Close()
	<-p.doneCh
	return err
}
