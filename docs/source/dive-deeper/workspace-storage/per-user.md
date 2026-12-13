# Per-User Storage

One claim can hold a private directory for each user, for example a network file system every user of a team mounts. A template mounts each user's directory with a `subPath` holding an identity template of [POSIX identity](../../concepts/templates/posix-identity.md): `{{ .User.Uid }}`, `{{ .User.Gid }}` or `{{ .Namespace.Gid }}`.

## Templated subPath

```yaml
spec:
  defaultVolumes:
    - name: private
      persistentVolumeClaimName: team-fs
      mountPath: /home/jovyan/private
      subPath: "users/{{ .User.Uid }}"
```

The admission webhook resolves the `subPath` for the workspace's owner and stores the result in the workspace, for example `users/2047113`. Each user thus mounts the same directory in every workspace and namespace. The template webhook rejects a `subPath` that does not render, references another input, or renders to an absolute path or one with empty or `..` segments.

```{important}
As with identity templates in security contexts, the template must set `runAsNonRoot: true` and `supplementalGroupsPolicy: Strict` in its `defaultPodSecurityContext`: the template webhook rejects it otherwise.
```

**Jupyter K8s** only resolves the path. The deployer chooses the directory layout, who creates each directory, and its mode. A workspace's own volumes cannot hold templated paths.

## Example: one directory per uid

[jupyter-deploy](https://github.com/jupyter-infra/jupyter-deploy) uses this layout on EFS. Root creates one parent directory, `users/`, with mode `1733`: each uid can create and enter its own entry, but can neither list the parent nor remove another user's entry.

A template init container, running as the user through the pod security context, creates the directory before the workspace container starts. Otherwise the kubelet creates it as root, which fails on file systems that squash root:

```yaml
spec:
  defaultInitContainers:
    - name: private-dir
      image: busybox:1.36
      terminationMessagePolicy: FallbackToLogsOnError
      command:
        - sh
        - -c
        - |
          uid=$(id -u)
          d=/users/$uid
          mkdir -m 0700 "$d" 2>/dev/null
          if [ -L "$d" ] || [ ! -d "$d" ]; then
            echo "$d is not a directory" >&2
            exit 1
          fi
          owner=$(stat -c %u "$d")
          if [ "$owner" != "$uid" ]; then
            echo "$d belongs to uid $owner, not $uid" >&2
            exit 1
          fi
          chmod 0700 "$d"
      volumeMounts:
        - name: private
          mountPath: /users
          subPath: users
```

The script fails the pod if the entry is a symlink, not a directory, or another uid's: another user could have created it to read the owner's files. An administrator removes such an entry, and the kubelet retries the init container.

```{tip}
With `FallbackToLogsOnError`, the pod status carries the script's error: `kubectl get pod <pod> -o jsonpath='{.status.initContainerStatuses[0].lastState.terminated.message}'`.
```

```{warning}
Avoid commands that follow symlinks, such as `mkdir -p`: another user could point the entry at the owner's files elsewhere on the claim.
```

## Securing it

Only the init container mounts `users/`. A workspace that mounts it, or the claim's root, can create other users' entries, so that their workspaces fail to start. Lock the template as described in [Locking shared volumes](index.md#locking-shared-volumes), and pin it to `OwnerOnly` so that nobody else connects to a workspace acting as its owner.

```{warning}
Leave `fsGroup` unset in the template, unless the claim's CSI driver ignores it (`fsGroupPolicy: None`). Otherwise the kubelet changes the group of every file on the claim to the user's, whatever the `subPath`, and locks teammates out of their shared directories.
```
