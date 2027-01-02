# Changelog

All notable changes to this module are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the module
follows [Semantic Versioning](https://semver.org/).

## Unreleased

### Fixed

- `WaitForTask` fails with `ErrTaskUnknown` for a task the platform does not
  know. It was reported as finished, whether the work was done or not.
  `CreateInstanceAndWait` then returns the instance only if it is there.
- `ListVolumes` no longer lists the disks of instances.
- `UpdateApp`: an empty, non-nil list (variables, ports, mounts, volumes, pull
  secrets, labels, annotations) removes what the app has. It was left out of
  the request, which keeps it; nil still does.
- Errors about an answer that cannot be read no longer quote its data.
- `DeleteTenant` waits for a deletion that takes longer than one request
  (removing the organisation's network can) instead of reporting a
  failure; it still returns blockers at once.

### Added

- Hosts published for an app, also under a domain of the tenant's own:
  `ExposureTarget.App`, `ExposureAppTargetsAvailable`, and why a host is not
  active yet: `Exposure.WaitingForDNS` and `Exposure.PendingReason`.
- `platform` package: a client for the RSO Cloud platform API.
- Sign-in with a service account, a ready access token, or a person's
  session (device sign-in with renewal).
- `Discover`: the sign-in endpoints and client are read from the gateway's
  configuration document when the caller sets neither, with the public
  cloud's values as the fallback.
- Typed operations for apps, instances, PostgreSQL clusters and backups,
  object storage, queues, topics, webhooks, scheduled jobs and messages,
  ingress routes, external services, middlewares, DNS records, container
  registries, secrets, SSH keys, volumes, Kubernetes clusters, service
  accounts, roles, scoped access and quotas.
- Waiters, paging helpers, retries for reads and error kinds.
- Cost estimates, personal SSH keys, ingress routes without a certificate
  and with transport settings per service.
- Preview: published hosts (`ExposeHost`, `UnexposeHost`, `ListExposures`,
  `GetExposure`), domains of your own (`RegisterDomain`, `VerifyDomain`,
  `ListDomains`, `RemoveDomain`) and DNS zones of your own (`CreateDNSZone`,
  `GetDNSZone`, `DeleteDNSZone`). `DNSZone` carries its status and name
  servers, `DNSRecord` its TTL, and MX is a record type.
- `WithWorkloadIdentity` and `WorkloadIdentitySource`: sign in with a
  projected Kubernetes service-account token, without a stored secret.
- `WithWorkloadIdentityScope`: the scope the workload sign-in asks for.
- Published hosts: `ExposureTarget.InsecureSkipVerify` (whether the
  certificate of an HTTPS target is checked; a new host with an HTTPS target
  has to say), `Exposure.Proxied` and `Exposure.ReplacedRecords`.
- `CreateDNSRecordWith` and `CreateDNSRecordInput`: create a DNS record
  with a TTL (60 to 86400 seconds, zones of your own only). `CreateDNSRecord`
  is unchanged and keeps the platform's default.
- `Error.Fields` and `FieldError`: the fields of an input the platform
  refused, each with its reason. `Error.Error` now ends with them, so a
  refused input reads `... (VALIDATION_ERROR): ttl: <reason>` instead of the
  general message alone.

- Organisations: `CreateTenant`, `TenantCreationQuota`, `GetTenant`, `ListTenants`, `TenantStatus`,
  `WaitForTenant` (with `TenantNotReadyError`), `DeleteTenant`,
  `TenantDeletionBlockers` and `TenantBlockers`. They work on a client
  without a tenant. They need a platform that offers `tenantStatus` and
  `deleteTenant`.
- `Client.ForTenant`: a client for another organisation that shares the
  sign-in.
- `Client.RenewToken` and the `Renewer` interface: replace the access token
  now, for example after joining an organisation. `ServiceAccountSource` and
  `RefreshingSource` implement it; `ErrTokenNotRenewable` otherwise.

- Inference API keys: `ListAIAPIKeys`, `FindAIAPIKey`, `CreateAIAPIKey`
  (with `AIAPIKeyInput`; the secret is in the answer once) and
  `RevokeAIAPIKey`. A key may be limited to some models and may expire.
- `GetAIModel`, and on `AIModel`: `Managed` (a model the platform provides
  and keeps), `Description`, `ModifiedAt` and `Details` (family, parameter
  size, quantization, format).

- Instance firewall: `GetInstanceFirewall`, `SetInstanceFirewallOptions`,
  `AddFirewallRule`, `UpdateFirewallRule`, `MoveFirewallRule` and
  `DeleteFirewallRule`. A change names the version (digest) of the list it was
  made from.
- Instance disks: `ListInstanceDisks`, `AttachInstanceVolume`,
  `DetachInstanceVolume`, `MoveInstanceVolume`, `DeleteInstanceVolume`. They
  are queued; `ListTasks` lists the tenant's background tasks.
- Instance backup schedules: `ListInstanceBackupSchedules`,
  `CreateInstanceBackupSchedule`, `UpdateInstanceBackupSchedule`,
  `DeleteInstanceBackupSchedule`.
- Metric alert rules: `ListMetricAlertRules`, `GetMetricAlertRule`,
  `CreateMetricAlertRule`, `UpdateMetricAlertRule`, `DeleteMetricAlertRule`.
- Kubernetes clusters: the control plane's size
  (`KubernetesClusterInput.ControlPlane`), autoscaled pools
  (`NodePool.Autoscaling`, `NodeGroup.Autoscaling`,
  `SetNodePoolAutoscaling`), `KubernetesCluster.KubeconfigAvailable` and
  `GetKubernetesOptions`. Reading a cluster needs a platform that offers
  autoscaled pools.
- Workers, containers that run all the time and serve no requests:
  `GetWorkerOptions`, `ListWorkers`, `GetWorker`, `CreateWorker`,
  `UpdateWorker`, `SetWorkerPaused`, `RestartWorker`, `WorkerLogs` and
  `DeleteWorker`. `UpdateWorker` replaces the whole definition.
- `IsRetryable`: whether the platform refused an operation for a reason that
  ends by itself, such as what is left of a deleted cache of the same name.
- Caches (managed Valkey): `GetCacheOptions`, `ListCaches`, `GetCache`,
  `GetCacheMemory`, `CreateCache`, `UpdateCache`, `RestartCache`,
  `RotateCachePassword`, `DeleteCache` and `WaitCacheReady`. A cache names the
  secret that holds its password; the API never returns the password.

- Inference token limits: `AIAPIKey.MonthlyTokenLimit` and
  `TokensThisMonth`, `AIAPIKeyInput.MonthlyTokenLimit`,
  `SetAIAPIKeyTokenLimit`; for one model `ListAIModelTokenLimits`,
  `SetAIModelTokenLimit` and `RemoveAIModelTokenLimit`.
- Quota changes: `RequestQuotaChange`, `PreviewQuotaChange`,
  `ListQuotaChanges`, `WithdrawQuotaChange`; `QuotaUsage.DefaultLimit` and
  `AutomaticUpTo`.
- Access to buckets without an access key for apps, workers and scheduled
  jobs: `GetBucketAccess`, `EnableBucketAccess`, `SetBucketAccess`,
  `DisableBucketAccess`.
- Bucket settings: versioning, public read, lifecycle and cross-origin rules,
  default retention; `CreateBucketWithObjectLock`, `Bucket.UsageKnown` and
  `ManagedBy`.
- `CreateScopedStorageKey`: an access key limited to some buckets, and
  `StorageKey.Scope`.
- Apps: `Command`, `Args`, health checks (`Probe`), private apps
  (`AppInput.Visibility`, `AppStatus.InternalURL`), `ListAppRevisions` and
  `SetAppTraffic`.
- PostgreSQL: the version of a new cluster, `ListPostgresVersions`,
  `PostgresCluster.Endpoints` with the read-only host, connection pooling.
- Notification channels of metric alert rules and
  `MetricAlertRuleInput.ChannelIDs`.
- Middlewares: IP allow list, rate limit, headers (with CORS and protective
  headers) and compression.
- DNS record types SRV and CAA.
- Instance snapshots and images; `CreateInstanceInput.ImageID`.
- Marketplace apps and instances.

### Changed

- This version needs a platform that offers the above: reading apps, buckets,
  access keys, PostgreSQL clusters, quotas, alert rules, middlewares and
  inference keys asks for the new fields.
- The module now needs Go 1.25 or newer.
