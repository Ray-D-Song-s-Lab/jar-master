# Independent database backup services

`jarmaster-backup-mysql` and `jarmaster-backup-postgres` own scheduling,
execution, WAL synchronization, retention and recovery. They do not depend on
`jarmaster.service` or the JarMaster Windows service. Restarting the web service
does not stop a backup or its future schedule. Each engine is serial internally;
the two engines can run concurrently.

## Build and install

`task build`, platform builds and releases embed the matching `backup-worker`
inside the JarMaster executable. Installation and `backup-service upgrade` release
it automatically under `run/backup-worker/releases/<content-hash>/`; users only
need to download JarMaster. The worker still runs as two independent system
services, with its own executable and lifetime.

The build prepares the worker first, then embeds it in main. The worker itself
has no embedded worker payload, so there is no recursive build or packaging.
Existing installations use:

```text
jarmaster backup-service install all
jarmaster backup-service upgrade all
jarmaster backup-service status all
```

Linux commands must run as root; Windows commands must run from an elevated
terminal. Linux uses systemd (including version 219); Windows uses the Service
Control Manager and separate process Job Objects. Services start at boot and
restart on unexpected failure. A disabled backup configuration leaves its
worker idle. Development can build `./cmd/backup-worker` explicitly and run it with
`--root ABSOLUTE_DIR --engine mysql --console` (or `postgres`) without
registering a service. `task dev` also prepares the native embedded worker.

The worker needs the existing configuration and database resources prepared by
JarMaster initialization. It does not extract resources, start HTTP or initialize
other JarMaster components. It reads configuration changes between jobs.

## Upgrade an existing installation

1. Wait for backups/restores from the old version to finish, then stop the old
   JarMaster. Do not start the old in-process scheduler alongside the workers.
2. Back up `run/database/manage.db` with SQLite's backup API, and preserve the
   configuration. Keep the previous binaries and helper scripts for rollback.
3. Install the corrected `chroot-mysql-pxb` and `chroot-pg-backup` helpers from
   their respective packages. Existing Linux helpers must contain the private
   mount namespace/recovery support; workers report an explicit error otherwise.
   JarMaster v0.1.41 also publishes both scripts as standalone release assets.
   Replace only the helper scripts, atomically, after verifying `SHA256SUMS`.
   Database reinstallation is unnecessary.
4. Place the new JarMaster in the installation directory. Run
   `backup-service install all` (or `upgrade all` for existing worker services),
   then start the new JarMaster. No adjacent worker download is required.
5. Check both workers, an incremental backup for each configured engine, and a
   full rotation. Perform a restore rehearsal in a disposable environment.

`backup-service upgrade all` uses the embedded worker, drains each running worker, waits
for its current task, installs an immutable version of the executable, and
restarts the independent services. Queued jobs stay queued. The previous
executable is retained under `run/backup-worker/releases`; an explicit
`backup-service upgrade all WORKER_BINARY` override remains available for
debugging or rollback to a compatible protocol version. Do not edit helpers or client-tool
directories while a backup or restore is running. If an upgrade command is
interrupted while draining, run `backup-service resume all` to allow new claims.

Ordinary web restarts/upgrades do not stop workers. A worker shutdown has a
60-second cleanup budget; a machine shutdown or forced termination can still
interrupt a backup. On Linux a lifetime migration lock enforces stopping workers before a move.
Installation-directory migration requires draining/stopping
both workers and an empty queue, then re-registering their absolute executable
and root paths after the move. Do not migrate a running worker's working files.

## Tasks and recovery

Existing `/api/{mysql,postgres}/backup/run`, `/restore` and `/delete` routes now
return `data.taskID` and `data.status` after acceptance. They do not wait for
completion. Pass a stable `requestID` to make a repeated submission idempotent.
POST `/api/{mysql,postgres}/backup/task` with `taskID` to query its durable state.
The status routes include worker availability and the current task.

A per-engine SQLite uniqueness constraint permits one outstanding operation.
OS locks prevent duplicate workers and overlapping direct helper calls. SQL
connections use WAL and a busy timeout for the web process and both workers.
Configuration snapshots and outcome journals live under `run/backup-tasks`;
Linux permissions and Windows ACLs restrict credentials to the service account
and administrators. Administrative confirmation passwords are not persisted.

Task phases are `queued`, `running`, `finalizing`, `succeeded`, `failed`,
`interrupted`, and `recovery_required`. Verified manifests and metadata are
journalled before publication/transactional activation. After a database commit
failure, the worker replays the journal rather than rerunning the backup tool.
A new full backup uses `creating`; the previous active chain remains usable
until the new chain commits. Incomplete increments never become baselines.

New Linux helpers mount in private namespaces. Existing global mounts are
reclaimed only when their source matches a registered backup/data path and
normal unmount succeeds. Unknown or busy mounts are preserved and reported;
force/lazy unmount is never used. An interrupted backup is not promoted merely
because files exist.

Interrupted restores block that engine. The console requires administrator
confirmation to retry the original restore or acknowledge that the database
has been checked. These operations are also available through the authenticated
`/backup/recovery/retry` and `/backup/recovery/acknowledge` routes, with `taskID`
and `confirmPassword`. Acknowledgement changes bookkeeping only; it never
repairs database files. PostgreSQL remote/manual-only restore restrictions remain.

Replication-slot ownership is saved before creation. Cleanup only releases an
inactive slot belonging to a failed set when the configured target and cluster
identity match. Unconfirmed ownership and active slots are preserved.

## Validation

```bash
node --test scripts/prepare-embed-resources.test.mjs
go test ./...
go test -race ./util/backupjobs ./util/backupservice ./appservice
pnpm --dir web check
pnpm --dir web build
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/backup-worker
```

Each helper repository includes `tests/backup-lifecycle-test.sh HELPER ENGINE`.
It creates disposable mount namespaces and substitutes only the database tool;
mounts, locks, signals, failures and recovery are real. It covers normal/error
exit, TERM/KILL, concurrent invocations, stacked known mounts and unknown mounts.
It is not a substitute for real database backup/restore or service-manager tests.

Before production rollout, run the service lifecycle matrix in a disposable
CentOS 7/Linux 3.10 VM and an elevated Windows VM: stop/kill/restart only JarMaster
mid-backup, leave it down across two schedule intervals, kill a worker, reboot,
upgrade while busy, and restore the resulting backups. Production databases
must not be used for intentional crash or recovery tests.

## Release package versions

JarMaster v0.1.41 pins chroot-mysql v0.1.21 and chroot-pg v0.1.18. Fresh
Linux installs receive the fixed helpers from those bundles. Existing installs
must update the two helper scripts before enabling their independent workers;
installing a new JarMaster binary alone does not replace database helper scripts.
