# Storage

A workspace mounts its own claim, optional shared volumes, and a memory-backed `/dev/shm`. See [Workspace storage](../../dive-deeper/workspace-storage/index.md) for details and secure layouts.

## Primary storage

`spec.storage` configures the workspace's own PersistentVolumeClaim, which persists when the workspace stops:

```yaml
spec:
  storage:
    size: 20Gi
    mountPath: /home/jovyan
    storageClassName: gp3
```

A template sets defaults and bounds with `primaryStorage`. See [Primary storage](../../dive-deeper/workspace-storage/primary.md).

## Secondary volumes

Workspaces can mount pre-existing claims, or `emptyDir` volumes, beside their own:

```yaml
spec:
  volumes:
    - name: datasets
      persistentVolumeClaimName: datasets
      mountPath: /home/jovyan/datasets
      subPath: namespaces/ml
      readOnly: true
```

`subPath` mounts a directory of the claim instead of its root, and must be relative, without empty or `..` segments. The directory must exist beforehand: otherwise the kubelet creates it as root, which fails on file systems that squash root, such as NFS or EFS. `readOnly` mounts the claim read-only for every container of the pod.

In a template's `defaultVolumes`, `subPath` may hold identity templates such as `users/{{ .User.Uid }}`, resolved for each workspace at admission (see [Per-user storage](../../dive-deeper/workspace-storage/per-user.md)); a workspace's own `subPath` cannot.

```{warning}
No two volumes may share a name or a mount path, and **Jupyter K8s** reserves the names `workspace-storage` and `workspace-shm`.
```

## Template default volumes

A template's `defaultVolumes` go to every workspace that declares no volumes of its own. `volumeOverrides: {allow: false}` holds workspaces to them, and `allowSecondaryStorages: false` forbids other volumes. See [Locking shared volumes](../../dive-deeper/workspace-storage/index.md#locking-shared-volumes).

## Shared memory

`sharedMemory: {}` mounts a memory-backed `/dev/shm` sized to the container's memory limit, for PyTorch's DataLoader and NCCL. A template sets it for its workspaces with `defaultSharedMemory`. See [Shared memory](../../dive-deeper/workspace-storage/shared-memory.md).
