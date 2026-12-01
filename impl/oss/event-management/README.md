# event-management — OSS

The single event spine. Every observable state change in the studio —
TMF resource lifecycle, MnS alarm fan-out, VES events from network
functions — lands here once and fans out to subscribers (closed loops,
incident management, portal). Consumers never tap side channels.

**Status:** Phase-1 implemented and integration-tested with intent-oss +
mns-northbound (one spine, correctly attributed sources) — `src/spine`
(bounded replay ring with backpressure-over-loss 429 when saturated
inside the retention window, filtered webhook fan-out with exponential
retry, park-after-failures announced as SubscriptionSuspendedEvent on
the spine itself, parked subs stay visible) and `src/north` (TMF688
publish/query/hub + the VES 7.x collector validating against the
embedded CommonEventFormat 30.2.1 draft-04 schema and wrapping events
as `VES.<domain>`). Module is fully self-contained (no external module deps beyond the
public libs); CI builds and tests it. Phase-1 bounds: in-memory
ring (chart PVC driver later); per-source ordering only.

## Contract

| Direction | Surface | Spec |
|---|---|---|
| North in | Event publish | TMF688 v4 `POST /tmf-api/event/v4/event` (`openapi/TMF688-Event-v4.0.0.swagger.json`) |
| North in | VES collector | VES 7.x `POST /eventListener/v7` (validated against `openapi/VES_CommonEventFormat_30.2.1.json`) |
| North in | Subscription hub | TMF688 `POST /tmf-api/event/v4/hub` (query-filtered) |
| North out | Notification delivery | webhook per subscriber callback, at-least-once |

## Behaviour

- **Ingest:** TMF688 events pass schema + `eventType` registry checks;
  VES events are validated against the vendored CommonEventFormat 30.2.1
  schema, then wrapped as TMF688 events (`event.event` carries the VES
  payload) so subscribers see one format.
- **Fan-out:** hub subscriptions carry a filter (eventType, source,
  correlationId); delivery is webhook POST with retry + exponential
  backoff; a subscriber that stays dead past the retry budget is parked
  and a `SubscriptionSuspendedEvent` is emitted (no infinite retry loops
  on the spine).
- **Buffer, not store:** events are retained in a short ring buffer
  (default 72h / 1M events) for replay-on-reconnect and NOC triage. The
  spine is not an event-sourcing database; anything needing history owns
  its own store.
- **Ordering:** per-source ordering is preserved; global ordering is not
  promised — consumers correlate on `correlationId`/`timeOcurred`
  (TMF688 field spelling) rather than arrival order.

## Layout

```
event-management/
  README.md
  openapi/
    TMF688-Event-v4.0.0.swagger.json         # from specs/tmf/open-apis/
    VES_CommonEventFormat_30.2.1.json        # from specs/onap/ — producer validation
  src/
    north/                # TMF688 server + hub
    ves/                  # VES 7.x collector + schema validation + wrap
    fanout/               # subscription registry, delivery, retry/park
    buffer/               # ring buffer + replay
  test/
    conformance/          # TMF688 CTK + VES sample corpus replay
```

## Cross-cutting

- **Producers in this repo:** intent-oss, service-ordering,
  provisioning-gateway (drift), charging-mediation (quota), mns-northbound
  (alarm/perf fan-out). Network VES producers arrive from the 5G core
  namespace — the chart's NetworkPolicy admits it explicitly.
- **Backpressure over loss:** ingest returns 429 before the buffer drops
  events; producers are expected to retry (TMF630 guidance).
- **Spec pins:** TMF688 v4.0.0, VES CommonEventFormat 30.2.1 — vendored
  in `specs/`.
