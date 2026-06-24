# Vex Operator

Vex Operator is a Kubernetes operator for running Vex, a Redis-protocol-compatible in-memory data store.

It manages Vex deployment, configuration, service discovery, health checks, and metrics exposure. Future versions will support autoscaling, cluster topology management, sharding, and rebalancing.

Vex speaks RESP, so existing Redis clients can connect to Vex without requiring a custom SDK.

## Scope

The v0.1 release focuses on running a single-node Vex instance reliably on Kubernetes. It creates:

- `VexInstance` CRD under `vex.dev/v1alpha1`
- `StatefulSet`
- `Service`
- `ConfigMap`
- `PodDisruptionBudget`
- persistent volume claim templates for `/data`
- liveness and readiness probes

The first version does not implement Redis Cluster compatibility, sharding, replication, key migration, failover, or production-grade autoscaling.

## Install CRDs

```bash
make install
```

## Run Locally

Run the controller against the current Kubernetes context:

```bash
make run
```

In another terminal, deploy a sample Vex instance:

```bash
kubectl apply -f config/samples/vex_v1alpha1_vexinstance.yaml
```

Check the managed resources:

```bash
kubectl get vexinstance cache
kubectl get statefulset,service,configmap,poddisruptionbudget -l app.kubernetes.io/instance=cache
```

## Connect to Vex

Forward the Vex Service locally:

```bash
kubectl port-forward service/cache-vex 6380:6380
redis-cli -p 6380 PING
```

## Example

```yaml
apiVersion: vex.dev/v1alpha1
kind: VexInstance
metadata:
  name: cache
spec:
  image: ghcr.io/pratyush-sngh/vex:latest
  replicas: 1
  port: 6380
  resources:
    requests:
      cpu: 250m
      memory: 256Mi
    limits:
      cpu: "1"
      memory: 1Gi
  config:
    maxMemory: 512mb
    evictionPolicy: allkeys-lru
  storage:
    size: 10Gi
```

## Configuration

The operator renders `spec.config` into `/etc/vex/vex.conf` and starts Vex with:

```bash
vex --config /etc/vex/vex.conf
```

The generated config always includes:

```conf
port 6380
host 0.0.0.0
reactor
data-dir /data
```

Additional supported fields include `maxMemory`, `evictionPolicy`, `workers`, `maxClients`, `logLevel`, and `noPersistence`.

## Storage

Vex data is mounted at `/data` from a StatefulSet `volumeClaimTemplates` entry. By default, each pod requests `10Gi` using the cluster default `StorageClass`.

```yaml
spec:
  storage:
    size: 20Gi
    storageClassName: fast-ssd
```

## Metrics

`spec.metricsPort` reserves a named Service and container port for a future Vex metrics endpoint. v0.1 does not assume that Vex exposes Prometheus metrics yet.

## Deploy the Controller

Build and push a controller image, then deploy it with Kustomize:

```bash
make manifests
docker build -t ghcr.io/pratyush-sngh/vex-operator:latest .
docker push ghcr.io/pratyush-sngh/vex-operator:latest
```

Update `config/manager/manager.yaml` to use that image, then:

```bash
make deploy
```
