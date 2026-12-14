# Primary Storage

**Jupyter K8s** creates a PersistentVolumeClaim for each workspace and mounts it in the primary container. The claim survives pod restarts, re-scheduling and stops; deleting the workspace deletes it.

## Workspace settings

```yaml
spec:
  storage:
    size: 20Gi
    mountPath: /home/jovyan
    storageClassName: gp3
```

| Field | Default | Description |
|-------|---------|-------------|
| `size` | Template default (typically `10Gi`) | Volume capacity |
| `mountPath` | `/home/jovyan` | Where the container mounts the volume |
| `storageClassName` | Cluster default | StorageClass that provisions the volume |

```{warning}
The storage class is immutable: changing it requires recreating the workspace, and with it the claim.
```

The admission webhook rejects a size below the claim's current capacity, since **Kubernetes** cannot shrink a volume.

## Template bounds

A template sets the defaults and bounds of its workspaces' storage:

```yaml
spec:
  primaryStorage:
    defaultSize: 10Gi
    minSize: 5Gi
    maxSize: 100Gi
    defaultStorageClassName: gp3
    defaultMountPath: /home/jovyan
```

The admission webhook rejects a workspace whose size falls outside `minSize` and `maxSize`.

## Ownership

The storage class decides who owns the volume, and **Jupyter K8s** mounts it as is. A workspace that runs as an arbitrary uid, for example under [POSIX identity](../../concepts/templates/posix-identity.md), needs write access to it. Set `fsGroup` in the template's pod security context, or pick a storage class that provisions world-writable volumes.
