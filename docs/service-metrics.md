# Service performance monitoring

The console sidebar shows the running JarMaster version returned by
`POST /api/config/system`. Release builds inject the tag through
`JARMASTER_VERSION` and Go linker flags; development builds use a Git revision
or `dev` fallback.

Jar, War and native service lists show CPU and physical memory usage in both
table and card views. Click a metric to open the history chart. CPU is expressed
as a percentage of the host's total logical CPU capacity; memory sums the RSS
of the service's processes, including descendants.

JarMaster collects running services every 10 seconds and retains 72 hours of
samples in a separate SQLite database, `run/database/metrics.db`. History starts
when this version is first run. Stopped services keep their history and do not
produce new samples. The collector runs inside the management process, so no
performance samples are collected while JarMaster is stopped. Independent
database backup services continue to run as before.

The authenticated `POST /api/metrics/history` endpoint accepts `serviceType`
(`jar`, `war`, or `native`), `serviceId`, and `range` (`1h`, `6h`, `24h`, or
`72h`). It returns downsampled average/peak history and the latest live sample.
Live samples use `ts`, `cpuPercent`, and `memBytes` fields.
