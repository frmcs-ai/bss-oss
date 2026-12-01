# SwLCM Helm chart

This chart deploys the single-writer BSS/OSS release authority. It fails
rendering unless the image is digest-pinned, an existing credential Secret is
named, and at least one explicit executor is configured.

The existing Secret contains `api-token` and one key per executor. Each value
is at least 32 non-whitespace characters. The portal mounts the same API token;
executor tokens are visible only to SwLCM.

```yaml
image:
  repository: registry.operator.example/oss/swlcm
  digest: sha256:<release-pipeline-digest>
credentials:
  existingSecret: swlcm-credentials
executors:
  - id: smo-east
    targetKind: gnb
    baseURL: https://smo-east.operator.example
    bearerTokenKey: smo-east-token
    timeout: 30s
    responseMaxBytes: 2097152
    allowLoopbackHTTP: false
```

The chart mounts an RWO PVC and therefore fixes the runtime at one writer with
a `Recreate` strategy. Move the repository interface to a transactional HA
store before increasing replicas.
