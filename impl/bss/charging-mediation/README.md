# charging-mediation — BSS

CHF ↔ BSS bridge for converged charging. Translates 3GPP Nchf
charging signalling into TMF usage / balance / bill events, and
routes rating + credit-control decisions back to CHF.

## Contract

| Direction | Surface | Spec |
|---|---|---|
| South in | Nchf_ConvergedCharging (CDR + CCR/CCA) | 3GPP TS 32.290, TS 32.291, TS 29.594 |
| South in | Nchf_OfflineOnlyCharging (CDR only) | 3GPP TS 32.290 |
| North out | Usage Management | TMF635 |
| North out | Usage Consumption (real-time tally) | TMF677 |
| North out | Prepay Balance (online debit/credit) | TMF654 |
| North out | Customer Bill (postpaid roll-up) | TMF678 |

Two paths share the same ingest:

- **Online (prepaid):** SMF/AMF → CHF → mediation → rating engine
  → TMF654 balance debit + TMF677 tally update → response converted
  back to Nchf CCA (`grantedUnits`, `quotaThreshold`, `validityTime`)
  on the round trip. Hard real-time budget (sub-100 ms p99 end to
  end) — prepaid is what makes this slot non-optional.
- **Offline (postpaid):** SMF/UPF → CHF → mediation → TMF635 CDR
  write → batch rating → TMF678 bill assembly. No latency budget on
  the ingest side; budget on the monthly close window.

## Layout (when scaffolded)

```
charging-mediation/
  README.md
  openapi/
    nchf-converged.yaml   # symlink to 3GPP 5G_APIs
    tmf635-usage.yaml     # symlink to specs/tmf/open-apis/
    tmf654-balance.yaml
    tmf677-consumption.yaml
    tmf678-bill.yaml
  src/
    nchf-server/          # CHF-facing HTTP/2 endpoints
    rating/               # online rating + grant decisions
    mediation/            # CDR normalisation + TMF event emit
    fanout/               # TMF event router (635/654/677/678)
  test/
    conformance/
      3gpp/               # CT replay against vendored CHF traces
      tmf/                # TMF Conformance Profile fixtures
```

## Cross-cutting

- **Rating policy** is declared per product offering in the catalog
  (TMF620) and pulled at session-grant time — no inline hard-codes.
- **Audit:** every Nchf transaction carries an `auditRef` propagated
  into the TMF event payload so a postpaid bill line can be traced
  back to the originating CCR.
- **Replay safety:** Nchf CCR sequence numbers gate idempotency; a
  duplicate CCR yields the same CCA without double-debiting.
- **Core dependency:** the CHF NF lands in `mmt-studio-5g6g-ha`
  during the core's Phase 4 (see `../mmt-studio-5g6g-ha/nf/chf/`).
  This slot is scaffolded ahead of that so the BSS contract is
  pinned before the core sends its first CCR.
