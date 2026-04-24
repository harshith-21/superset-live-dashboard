# upi-datagen

A small Go datagen that emits realistic-looking UPI transaction JSON messages
onto a Kafka topic. Built to stress-test the Kafka → Pinot → Superset pipeline
described in the [Medium article](../../content/MEDIUM_ARTICLE.md).

## What makes it "realistic"

- **Diurnal curve** — a two-hump traffic shape peaking around 12:30 PM and
  8:00 PM IST, with a ~15% floor between 2–4 AM. This is on by default
  (`-mode diurnal`). See `internal/generator/distributions.go::DiurnalMultiplier`.
- **Jitter** — a per-second random multiplier (`-jitter-pct`, default 10%)
  so the stream doesn't look like a square wave even during flat sections.
- **User / merchant pools** — ~100k synthetic VPAs with realistic bank handles
  (`oksbi`, `okhdfcbank`, `ybl`, `paytm`, …) and ~20k merchants with sticky
  category + city. Sampled via a power-law so a small minority of users drive
  most of the traffic, matching real consumer-payments behaviour.
- **Log-normal amounts** — median ~Rs 180, mean ~Rs 420, heavy right tail so
  p99 lands in the Rs 20k–80k range; about 0.5% of txns spike into
  Rs 1L–2L territory.
- **Status mix** — ~97% `SUCCESS`, ~2% `FAILED` (weighted `failure_reason`),
  ~1% `PENDING`.
- **App share** — skewed PhonePe / GPay with a long tail (Paytm, BHIM, CRED,
  AmazonPay, WhatsAppPay, Navi).
- **Geo** — each txn has `city`, `area`, and jittered `lat`/`lon` so the
  Superset geo-map renders convincingly.

## Modes

- `-mode diurnal` *(default)* — peak × diurnal-multiplier, so a day of running
  this looks like a day of real UPI traffic.
- `-mode peak-sustained` — pin at `-peak-tps` with jitter, i.e. "run the NPCI
  peak all day". This is what the Medium article's headline benchmark uses.
- `-mode constant` — pin at `-avg-tps` with jitter.

## Rough sizing (NPCI March 2026, 22.64 B txns/month)

- Avg: ~8,500 TPS
- Peak (≈3.5× avg): ~30,000 TPS — the default `-peak-tps`
- Stretch (≈5× avg): ~42,000 TPS

## Build

```bash
# from this folder
go mod tidy
go build -o bin/upi-datagen ./cmd/datagen
```

Or use the top-level cross-compile script for a static `linux/amd64` binary:

```bash
cd ../shellscripts   # from code/datagen → live-dashboards/code/shellscripts
./build.sh
```

## Run — local, no Kerberos

```bash
./bin/upi-datagen \
  -brokers localhost:9092 \
  -topic upi_txns \
  -mode diurnal \
  -peak-tps 30000 \
  -workers 16
```

## Run — ODP, Kerberised Kafka, peak sustained

```bash
./bin/upi-datagen \
  -brokers kafka1.odp.internal:9093,kafka2.odp.internal:9093,kafka3.odp.internal:9093 \
  -topic upi_txns \
  -mode peak-sustained \
  -peak-tps 30000 \
  -jitter-pct 10 \
  -workers 32 \
  -sasl \
  -kerberos-service kafka \
  -kerberos-realm ODP.INTERNAL \
  -kerberos-principal datagen \
  -kerberos-keytab /etc/security/keytabs/datagen.keytab \
  -kerberos-config /etc/krb5.conf
```

Add `-tls` on top if the Kerberised listener is `SASL_SSL` rather than
`SASL_PLAINTEXT`.

## Message shape (one line of output)

```json
{
  "txn_id": "5f7a9c2e-1a03-4b7e-9f4a-2e1d8b0c7f33",
  "from_vpa": "rahul.kumar4821@okhdfcbank",
  "to_vpa": "chaicafe3021@okicici",
  "from_bank": "HDFC",
  "to_bank": "ICICI",
  "amount": 1249.50,
  "currency": "INR",
  "status": "SUCCESS",
  "failure_reason": null,
  "device": "ANDROID",
  "app": "GPay",
  "city": "Bengaluru",
  "area": "Koramangala",
  "lat": 12.9352,
  "lon": 77.6245,
  "merchant_category": "FOOD",
  "is_p2p": false,
  "ts": 1761912345678
}
```

`ts` is epoch milliseconds to match the Pinot schema
(`"format": "1:MILLISECONDS:EPOCH"`).

## Expected output on stdout

Every 5 seconds the binary logs a one-liner like:

```
2026/04/19 12:34:56 stats: sent=1500123 (+30021/s) failed=0 (+0.0/s)
```

If `failed` is growing, check broker connectivity / Kerberos ticket validity
first.
