#!/usr/bin/env bash
# End-to-end smoke test against a running docker-compose stack.
# Generates a reference + reads, submits a sample, waits for completion and
# downloads the merged result.
set -euo pipefail

export S3_ENDPOINT="${S3_ENDPOINT:-localhost:9000}"
export S3_BUCKET="${S3_BUCKET:-biostream}"
export S3_ACCESS_KEY="${S3_ACCESS_KEY:-minioadmin}"
export S3_SECRET_KEY="${S3_SECRET_KEY:-minioadmin}"
export S3_USE_SSL="${S3_USE_SSL:-false}"

URL="${INGESTION_URL:-http://localhost:8080}"
BIOCTL="${BIOCTL:-go run ./cmd/bioctl}"
N="${READS:-5000}"

mkdir -p testdata

echo "==> generating + uploading reference"
$BIOCTL ref --name reference --length 50000 --seed 1

echo "==> generating ${N} reads"
$BIOCTL reads --ref-name reference --n "${N}" --len 120 --mut 0.01 --seed 2 --out testdata/reads.fastq

echo "==> submitting sample"
ID=$($BIOCTL submit --url "$URL" --name e2e testdata/reads.fastq | awk '{print $NF}')
echo "    sample id: $ID"

echo "==> waiting for completion"
$BIOCTL status --url "$URL" --id "$ID" --wait --timeout 180s

echo "==> downloading result"
$BIOCTL get --id "$ID" --out testdata/result.tsv

TOTAL=$(($(wc -l < testdata/result.tsv) - 1))
MAPPED=$(awk -F'\t' 'NR>1 && $9==1' testdata/result.tsv | wc -l)
echo "==> done: ${TOTAL} alignments, ${MAPPED} mapped"
head -3 testdata/result.tsv
