# Svarog load generator

Create a dedicated project and client (for example **Performance Test → Load
Generator**). Copy that client's connection URL from Svarog. For live tests,
give a regular viewer access only to this project and complete the initial
password change.

The generator uses `svaroglog.Setup` and `slog.Logger.InfoContext` for the
probe, warm-up and measured records. It logs `Order created` with `order_id`
and `amount` attributes. Console output for these records is disabled to
exclude terminal I/O. A wrapper reports handler errors to the generator so it
can stop immediately on a rejected record.

## Selecting the target

- `SVAROG_CONN_STRING` selects the broker, project and client:
  `svarog://<host>:<port>/logs.<project-uuid>.<client-uuid>?token=<credentials>`.
  To switch clients, copy the new client's entire URL, including its token.
- Choose `-live URL` or `-publish-only`. Each run gets a fresh instance UUID.
  `-live` takes the web origin of the same installation. The generator signs in
  with `SVAROG_PERF_USER` and `SVAROG_PERF_PASSWORD` to open the WebSocket
  for the same project and client.
- `-publish-only` needs just `SVAROG_CONN_STRING`. It waits for JetStream
  acknowledgements. Check persistence separately in Svarog.

## Running a test

Build locally and run the binary on a machine with access to the selected
endpoints. Supply the environment variables through a secret manager or
the shell. No database access or broker administration credentials are required.

```bash
CGO_ENABLED=0 go build -o build/perf-test ./cmd/perf-test
./build/perf-test -live https://logs.example.org -rate 1 -duration 1m
./build/perf-test -live https://logs.example.org -rate 100 -duration 2m
./build/perf-test -publish-only -rate 250 -max-pending 256 -duration 30s -out-dir build/perf/test-1
```

`-max-pending` limits the number of simultaneous unconfirmed publications
(1–1,024, default 32). The 4 MiB publication budget and the separate local
queue of up to 1,024 messages or 16 MiB still apply.

HTTP is allowed only on loopback, e.g. `-live http://127.0.0.1:1323`.
The generator prints the project, client and instance IDs, then waits for
one probe to be acknowledged and, in live mode, delivered via WebSocket. Test logs
use the client's regular archival policy. Monitor shared traffic under
**Administration → Performance** and stop if other clients are affected.

A local rejection, socket error, 10,000 outstanding test logs or a 10-second
delay stops the run. Limits: 5,000 logs/s, one hour per phase and one million
logs including optional `-warmup`.

## Reports

`-out-dir` defaults to `build/perf/results` relative to the working directory.
The generator creates the directory and appends one row per measurement.
Use separate directories for concurrent runs. Join files on `run_id`.

- `publish.csv` records the selected window, admissions, rejections, confirmations
  and P50/P95/P99 times in milliseconds for confirmed messages. `queue` covers
  the start of the logging call through the first publish attempt, including
  formatting and local queueing. `ack` covers that attempt through
  the publisher observing the acknowledgement, including retries and time spent
  waiting for earlier confirmations.
- In live mode, `live.csv` records local admissions, rejections, unique WebSocket
  deliveries, unseen logs, duplicate deliveries and P50/P95/P99 from logging to
  WebSocket receipt. The times include server-side HTML rendering and exclude
  browser painting.

The probe and warm-up are excluded. Check `completed` before
comparing runs. A failed run stops collecting observations before `svaroglog`
drains its queue. Some records may still reach the broker during shutdown.
