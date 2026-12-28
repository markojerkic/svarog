# Svarog load generator

Create a dedicated project and client (for example **Performance Test → Load
Generator**). Copy that client's connection URL from Svarog. Give a regular
viewer access only to this project and complete the initial password change.

## Selecting the target

- `SVAROG_CONN_STRING` selects the broker, project and client:
  `svarog://<host>:<port>/logs.<project-uuid>.<client-uuid>?token=<credentials>`.
  To switch clients, copy the new client's entire URL, including its token.
- `-live` is the web origin of the same installation. The generator signs in
  with `SVAROG_PERF_USER` and `SVAROG_PERF_PASSWORD` to open the WebSocket
  for the same project and client. Each run gets a fresh instance UUID.

## Running a test

Build locally and copy the binary to a compatible machine with access to both
addresses. Supply the three environment variables through a secret manager or
the shell. No database access or broker administration credentials are required.

```bash
CGO_ENABLED=0 go build -o build/perf-test ./cmd/perf-test
./build/perf-test -live https://logs.example.org -rate 1 -duration 1m
./build/perf-test -live https://logs.example.org -rate 100 -duration 2m
```

HTTP is allowed only on loopback, e.g. `-live http://127.0.0.1:1323`.
The generator prints the project, client and instance IDs, then waits for
one probe to arrive via WebSocket before starting the workload. Test logs
use the client's regular archival policy. Monitor shared traffic under
**Administration → Performance** and stop if other clients are affected.

A local rejection, socket error, 10,000 outstanding test logs or a 10-second
delay stops the run. Limits: 5,000 logs/s, one hour per phase and one million
logs including optional `-warmup`.

`live.csv` records local admissions, rejections, unique WebSocket deliveries,
unseen logs, duplicate deliveries and P50/P95/P99 from enqueue to WebSocket
receipt. The times include server-side HTML rendering and exclude browser
painting. The probe and warm-up are excluded. Check `completed` before
comparing runs: unseen logs may still be in flight or stored in the database.
