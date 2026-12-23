# Health endpoint

The API serves unauthenticated `GET /healthz`. It checks the local management
database with a read-only query and a one-second deadline. It then waits at
most one second until standard error accepts the log entries in the queue.
Success returns `200` and `{"status":"ok"}`. A failed check returns `503`,
`"status":"unavailable"`, and one `reason`. Both responses use
`Cache-Control: no-store`.

| Reason | Meaning |
| --- | --- |
| `database` | The management database did not answer the query. |
| `log_output` | Standard error is blocked, too slow, or refuses log entries. |

The API continues to serve requests when the reason is `log_output`. The log
cannot show this condition, so monitor the response of this endpoint. The
usual cause is a container runtime that stopped its read of the log. Replace
the container to restore the log.

## Log output

Log calls never wait for standard error. They add entries to a queue in
memory, and one writer sends the queue in order. The queue holds up to 8 MiB
of entries. When it is full, new entries are lost. When the queue is empty
again, the writer adds the warning `log entries lost` with the number of lost
entries in `entries`. An entry that standard error refuses also counts as
lost.

A stop waits at most one second for the queue. The entries that remain are
lost. After startup, the process records a fatal error as `proxy stopped` in
the same log. If the reader closes the pipe, the operating system stops the
process.

The entries of the Go log package, Gin, GORM, and gRPC use the same queue. All
entries go to standard error. The `GRPC_GO_LOG_*` variables have no effect.

## Scope

The probe does not verify provider credentials, dispatch providers, or
record usage or audit events. Successful probes produce no routine request
events. Failed probes retain error evidence.

Local startup and production readiness use `/healthz`. Capability and
configuration endpoints remain available for their application functions.
Authentication and frontend integration checks remain in their test suites.
Docker probes keep failure output. They use a one-second startup interval,
a 30-second steady interval, and a 30-second startup period.

The site renderer copies `site/healthz` into the publication artifact.
The local frontend already applies the no-store header to all resources.
GitHub Pages uses its production cache policy for the static health resource.
The operator approved this exception on 2026-09-04. API and local health
responses still require `Cache-Control: no-store`.
A cached Pages response proves artifact availability, not current API readiness.
