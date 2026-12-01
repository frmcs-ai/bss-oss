# AI Canvas — intent fulfilment degradation predictor (phase 2)

IG1251-shaped canvas. Status: **planned** — phase 1 of `intent-oss` is
rule-based and carries no model. Refine this canvas against the official
IG1251 template once the PDF lands in `specs/tmf/ai-intent/`.

| Field | Value |
|---|---|
| Use case | Predict that an in-force intent will degrade before its TS 28.554 KPI targets are breached, so re-decomposition happens ahead of SLA impact |
| AI capability | Time-series forecasting / anomaly scoring over KPI series scoped per intentExpectation |
| Consumer | `intent-oss` assessment stage (decide: keep / escalate / re-decompose) |
| Data in | TS 28.552 measurements + TS 28.554 KPIs (Prometheus), intent scope metadata (TMF921), MDA outputs (TS 28.104 via `mda-adapter`) |
| Data out | Per-expectation degradation probability + horizon; attached to `fulfilmentInfo` and `intentReport` |
| Model lifecycle | Managed per TS 28.105 (training/inference MOIs) and exposed via TMF915 once `ai-management` is scaffolded |
| Human oversight | Predictions only accelerate the existing decide stage; actions remain bounded by loop policy (AN L3 — no new action classes) |
| Governance | NIST AI RMF: Map 1.1 (context documented here), Measure 2.5 (prediction quality tracked against realized breaches), Manage 2.2 (rollback = disable predictor, loop reverts to rule-based). No personal data — network KPIs only, GDPR n/a |
| Risks | False positives → churn from needless re-decomposition (mitigate: hysteresis + minimum-confidence gate); training-serving skew across slices (mitigate: per-slice eval) |
