# Per-Namespace Storage

A claim shared by several teams can hold a directory per namespace, which every member of the namespace reads and writes. Members share files through a group: the namespace's gid under [POSIX identity](../../concepts/templates/posix-identity.md), from its `workspace.jupyter.org/posix-gid` label.

## Directory

The deployer creates the directory, since workspaces do not run as root. Make it owned by root and the namespace's gid, with mode `2770`: only members enter it, and the setgid bit gives new files the namespace's group. For example, for a namespace with gid `2130706500`:

```sh
mkdir -p /fs/namespaces/ml
chown 0:2130706500 /fs/namespaces/ml
chmod 2770 /fs/namespaces/ml
```

On EFS, an access point with a root directory and creation info does the same.

```{tip}
Members need a `umask` of `0002` for teammates to edit their files: set it in the image's shell profile or entrypoint.
```

## Templates

A template mounts the directory, and adds the namespace's gid to its workspaces' groups:

```yaml
spec:
  defaultPodSecurityContext:
    runAsNonRoot: true
    supplementalGroupsPolicy: Strict
    runAsUser: "{{ .User.Uid }}"
    runAsGroup: "{{ .User.Gid }}"
    supplementalGroups: ["{{ .Namespace.Gid }}"]
  defaultVolumes:
    - name: shared
      persistentVolumeClaimName: team-fs
      mountPath: /home/jovyan/shared
      subPath: namespaces/ml
```

```{tip}
To serve every namespace with one template, name each directory after its gid: `subPath: "namespaces/{{ .Namespace.Gid }}"`. Put that template in the controller's default template namespace, which workspaces of every namespace can reference.
```

A shared template runs its workspaces as the namespace's gid (`runAsUser` and `runAsGroup` set to `{{ .Namespace.Gid }}`), so their files belong to the team rather than to whoever created the workspace. A private template can mount the same directory beside a [per-user](per-user) one.

## Securing it

Every member of a namespace can read and write its directory, by design. A workspace that mounts the claim's root, however, can reach the directory of every namespace whose group it belongs to, and see the other namespaces' names. Lock every template as described in [Locking shared volumes](index.md#locking-shared-volumes).

```{warning}
Leave `fsGroup` unset in templates that mount the shared claim, unless its CSI driver ignores it (`fsGroupPolicy: None`). Otherwise the kubelet changes the group of every file on the claim.
```

```{warning}
Let only cluster administrators set `workspace.jupyter.org/posix-gid` on namespaces: copying a team's gid joins that team.
```
