# HTTP/2 bandwidth experiment, December 18, 2026

**Decision** — Keep the complete response decoder for real searches. With an
8 KiB HTTP/2 stream window, stopping after the first GraphQL `data` object
saved 86.6% on one direct listing comparison. Reading only that object can
hide errors and corrections. The paid proxy comparison was inconclusive.
No changes to the deployed service, rate limits or production transport.

## Live measurements

Signed-out `desk` search, 5 km around San Francisco Civic Center. Each run
started a connection with a search, then used the first candidate for a full
detail read and a separate partial read on the same connection. Both reads
negotiated Brotli. The partial decoder compared the target ID, nonempty
description and both coordinates against the full decoder in memory.
No identifiers, listing contents, user locations or credentials are recorded.

| Direct HTTP/2 stream window | Cold feed bytes | Full detail bytes | Partial at close | Partial after 1 s | Reduction on detail | Full / partial ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Default | 18,387 | 106,424 | 105,872 | 105,872 | 0.5% | 1,358 / 999 |
| 8 KiB | 19,325 | 106,146 | 14,207 | 14,207 | 86.6% | 1,514 / 917 |

Both feeds contained 15 candidates. Each partial read matched the corresponding
full read after 16,127 decoded JSON bytes. Counts are socket reads plus writes,
including TLS, HTTP/2 control traffic and request bytes. The reduction is
`1 - settled partial / full` within a row. One pair per setting cannot
establish typical latency, a per-search saving or a billable byte count.
Times exclude the one-second settling waits and include any client pacing
during the call. Spacing was increased after these measurements.

The smaller window limits how far the sender can get ahead of the decoder.
It only helps when the client stops reading. A full read can get slower
because the sender needs additional window updates. The earlier
[default-window gzip test](DEPLOYMENT.md#december-17-2026--local-location-and-filtering-tests)
also saw bytes arriving after close.

### Configured residential proxy

- **8 KiB.** The initial search returned the upstream throttling error with
  a 60-second cooldown. Neither detail request ran.
- **4 KiB, separate run after cooldown.** The feed returned 15 candidates
  using 19,432 socket bytes. The full detail read failed with
  `upstream_unavailable`. No partial read ran. This error does not identify
  the cause. Testing then stopped.

Neither run produced a usable pair. A Facebook rate-limit signal alone
does not establish a DataImpulse throttle. No provider billing measurements
or Railway results are available for this experiment.

## Controlled local proxy replay

A local HTTP CONNECT proxy forwarded only to a loopback TLS server. Each
fixture used a fixed ID, point and description with deterministic padding
in the data and extensions. Each cell used one warm-up and five alternating
pairs of full and partial reads on a reused HTTP/2 connection. All 40
partial reads matched the three target fields. Reported values are median
socket bytes on the origin-facing side of the proxy, including requests.
Waits were 50 ms after each full read and 100 ms after each partial read.
The client-facing partial medians agreed with the proxy measurements.

| Brotli body bytes | Window | Full median | Partial median | Partial range | Saved |
| ---: | --- | ---: | ---: | ---: | ---: |
| 99,032 | Default | 101,592 | 101,483 | 101,483–101,518 | 0.1% |
| 99,032 | 16 KiB | 101,688 | 35,003 | 34,980–35,015 | 65.6% |
| 99,032 | 8 KiB | 102,030 | 18,575 | 18,552–18,587 | 81.8% |
| 99,032 | 4 KiB | 102,978 | 14,558 | 14,535–14,570 | 85.9% |
| 113,659 | Default | 116,219 | 116,181 | 116,158–116,193 | 0.0% |
| 113,659 | 16 KiB | 116,366 | 51,465 | 51,465–51,500 | 55.8% |
| 113,659 | 8 KiB | 116,787 | 35,094 | 35,094–35,129 | 70.0% |
| 113,659 | 4 KiB | 117,880 | 27,060 | 27,060–27,095 | 77.0% |

The larger fixture moved more bytes ahead of the cutoff (20,000 random
padding bytes instead of 5,400 before base64 encoding). Both used 93,000
padding bytes after it. Results depend on payload order, compression and
read-ahead. Loopback does not model residential latency or proxy billing.

## Correctness and next decision

`TestPrefixComparison` demonstrates two cases in which the partial read
matches the reference and would give the wrong answer. A trailing rate-limit
error requires a cooldown. A later patch changes the location and could
reverse a radius decision. Production must keep processing both. Smaller
windows alone slightly increased full-response bytes in the replay.
Prefer a source operation that returns a complete small response, or avoid
an entire detail request through the existing filters and coordinate cache.

## Reproduction

From `apps/mcp`, run the loopback replay without Facebook or proxy credentials.
The synthetic test is opt-in and independent of the live cooldown.

```sh
MCP_WINDOW_REPLAY=1 go test -race ./internal/marketplace -run '^TestWindowReplay$' -count=1 -v
go test ./internal/marketplace -run '^Test(PrefixComparison|ProbeCooldown)$' -count=1
```

The separate live test is `TestWindowProbe` in
[window_probe_test.go](internal/marketplace/window_probe_test.go).
It requires explicit `MCP_WINDOW_PROBE` (`direct` or `proxy`) and
`MCP_WINDOW_KIB` (0 for default, 4, 8 or 16). Proxy mode requires the existing
`FACEBOOK_PROXY_URL`. One run makes at most three requests. Stop on source
errors. The location and window probes now pause 15 seconds between
requests. The opt-in Go network tests share a 10-minute cooldown after a run
in the same local user's temporary directory. These are conservative test
settings, not measured rate limits or a guarantee against throttling.
Other machines, Railway and the separate Python smoke script do not share
this local guard.
