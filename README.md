# Live dashboards — UPI stream demo

## Overview

This repository is a **small, script-driven demo** of a live analytics path: **synthetic UPI-style transactions** are produced as JSON, written to **Apache Kafka** (Kerberos / SASL where required), ingested by **Apache Pinot** as a realtime table, and then queried from **Apache Superset** or any Pinot-capable SQL client for dashboards.

The repo contains:

- a **Go** Kafka producer (`datagen/`) with rate modes and Kerberos-aware options;
- **bash** helpers (`shellscripts/`) for Kafka admin, Pinot REST (schema + table), and running the producer;
- **Pinot** table artifacts (`pinot/`: schema + realtime table template).

Everything below assumes **this directory is the Git repository root** (paths start with `./` from here).

---

## Screenshots

![architecture](./media/architecture-go-kafka-pinot-superset.png)

![superset dashboard](./media/dashboard.png)

---

## Demo video

[Demo video](https://youtu.be/LERng2lzx_0?si=63vcJyQlZtn7OYH7)

---

## Contents

- [Live dashboards — UPI stream demo](#live-dashboards--upi-stream-demo)
  - [Overview](#overview)
  - [Screenshots](#screenshots)
  - [Demo video](#demo-video)
  - [Contents](#contents)
  - [What you get](#what-you-get)
  - [Repository layout](#repository-layout)
  - [Prerequisites](#prerequisites)
  - [Quick start](#quick-start)
  - [Pipeline (step by step)](#pipeline-step-by-step)
    - [0. One-time prep](#0-one-time-prep)
    - [1. Kafka — topic](#1-kafka--topic)
    - [2. Pinot — schema + realtime table](#2-pinot--schema--realtime-table)
    - [3. Datagen — load](#3-datagen--load)
  - [Configuration](#configuration)
  - [Resetting the demo](#resetting-the-demo)
  - [Further reading](#further-reading)

---

## What you get

| Piece | Role |
|--------|------|
| **Go datagen** | High-throughput JSON producer (diurnal / peak / constant modes, Kerberos-aware). |
| **Shell toolkit** | `kafkactl`, `pinotctl`, Kerberos helpers, `build.sh` — wired through `shellscripts/env.sh`. |
| **Pinot** | `schema.json` + `realtime.tpl` for a realtime table on your Kafka topic. |
| **Superset / BI** | Not automated here; point your tool at Pinot after the table is live. |

---

## Repository layout

```
.
├── datagen/                 ← Go module (UPI-style payload → Kafka)
├── pinot/
│   ├── schema.json
│   └── realtime.tpl
├── shellscripts/
│   ├── env.sh               ← shared env + LIVE_DASHBOARDS_ROOT
│   ├── krbclt.sh
│   ├── kafkactl.sh
│   ├── pinotctl.sh
│   ├── upi-datagen.sh
│   └── build.sh
├── client.properties        ← optional; kafkactl can bootstrap from keytab
├── env.local.sh             ← optional overrides (typically gitignored)
└── README.md
```

---

## Prerequisites

- **Cluster**: Kafka + Pinot; optional Superset or similar on top of Pinot.
- **Kerberos**: keytabs the scripts expect (`KAFKA_*`, `PINOT_*`, `UPI_*` — see `shellscripts/env.sh`).
- **Edge node tools**: `bash`, `curl`, `kinit` / `klist`, `go` (only if you build the producer locally).
- **Naming**: `KAFKA_TOPIC` must match the topic substituted into `pinot/realtime.tpl` and the topic you create in Kafka. Align schema / table names in env if you change defaults.

---

## Quick start

From the **repository root**, with tickets / keytabs valid as needed:

```bash
./shellscripts/build.sh
./shellscripts/kafkactl.sh list
./shellscripts/kafkactl.sh create
./shellscripts/pinotctl.sh create-live
./shellscripts/upi-datagen.sh
```

Then connect **Superset** (or another client) to Pinot, add a dataset on your realtime table, and build charts.

---

## Pipeline (step by step)

### 0. One-time prep

- Provide or generate **`client.properties`** for Kafka (or use `kafkactl.sh` helpers that build from a keytab when configured).
- Build the static Linux producer: `./shellscripts/build.sh` → binary under `datagen/bin/`.
- Optional: add **`env.local.sh`** at the path your `shellscripts/env.sh` uses for overrides (brokers, Pinot URL, topic, keytabs, etc.).

### 1. Kafka — topic

```bash
./shellscripts/kafkactl.sh list
./shellscripts/kafkactl.sh create              # uses env for name / partitions / RF
# ./shellscripts/kafkactl.sh create my-topic   # explicit name
```

### 2. Pinot — schema + realtime table

```bash
./shellscripts/pinotctl.sh render              # optional: inspect rendered JSON
./shellscripts/pinotctl.sh create-live         # POST schema + POST table
# or: submit-schema && create-table
./shellscripts/pinotctl.sh list-tables
./shellscripts/pinotctl.sh table-status
```

Stream settings in the rendered table must match how **Pinot** reaches **Kafka** (security protocol, SASL, broker list). Cluster-side JAAS / consumer identity for Pinot is outside this repo.

### 3. Datagen — load

```bash
./shellscripts/upi-datagen.sh
```

Keep the JSON shape aligned with **`pinot/schema.json`** so ingestion stays clean.

---

## Configuration

| Mechanism | Purpose |
|-----------|---------|
| **`shellscripts/env.sh`** | Defaults: brokers, `KAFKA_HOME`, Pinot URL, paths to schema/template and datagen binary, timeouts. |
| **`env.local.sh`** | Overrides; sourced when present — see `env.sh` for the exact location. |
| **`client.properties`** | Kafka CLI / `kafkactl` merged config; path from `KAFKA_CLIENT_PROPERTIES`. |

`LIVE_DASHBOARDS_ROOT` is derived inside `env.sh` so paths stay consistent when you invoke `./shellscripts/<tool>.sh`.

---

## Resetting the demo

1. Stop **datagen**.
2. Drop the **Pinot** table (`./shellscripts/pinotctl.sh delete-table … --yes`).
3. Delete the **Kafka** topic (`./shellscripts/kafkactl.sh delete TOPIC --yes`).
4. Remove related assets in **Superset** (datasets / charts / dashboards) if you created them.
5. Recreate topic → `create-live` → start datagen again.

---

## Further reading

- [`datagen/README.md`](./datagen/README.md) — Go module, modes, Kerberos and rate knobs.
