package platform

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/validator"
	"github.com/vektah/gqlparser/v2/validator/rules"
)

type recorded struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

// TestDocumentsMatchTheSchema calls every typed operation against a server
// that only records what it is sent, and then checks each recorded document
// and its variables against the schema snapshot in testdata. An operation,
// field, argument or input the platform does not have fails here. The
// snapshot is refreshed with internal/schemasnap.
func TestDocumentsMatchTheSchema(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("testdata", "schema.graphql"))
	if err != nil {
		t.Fatal(err)
	}
	schema, err := gqlparser.LoadSchema(&ast.Source{Name: "schema.graphql", Input: string(source)})
	if err != nil {
		t.Fatal(err)
	}

	var calls []recorded
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/graphql" {
			var call recorded
			_ = json.Unmarshal(raw, &call)
			calls = append(calls, call)
		}
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	defer server.Close()
	c, err := New(WithTenant("acme"), WithAccessToken("token"), WithEndpoint(server.URL+"/graphql"))
	if err != nil {
		t.Fatal(err)
	}
	everyOperation(context.Background(), c)

	if len(calls) < 150 {
		t.Fatalf("only %d operations were recorded; everyOperation is incomplete", len(calls))
	}
	seen := map[string]bool{}
	for _, call := range calls {
		if seen[call.Query] {
			continue
		}
		seen[call.Query] = true
		document, errs := gqlparser.LoadQueryWithRules(schema, call.Query, rules.NewDefaultRules())
		if len(errs) > 0 {
			t.Errorf("%s\n  %v", call.Query, errs)
			continue
		}
		for _, operation := range document.Operations {
			if _, err := validator.VariableValues(schema, operation, call.Variables); err != nil {
				t.Errorf("%s\n  variables %v: %v", call.Query, call.Variables, err)
			}
		}
	}
}

// everyOperation calls each typed operation once. Results and errors do not
// matter here; the requests do.
func everyOperation(ctx context.Context, c *Client) {
	text, yes, n := "x", true, 1
	_, _ = c.Me(ctx)
	_, _ = c.Permissions(ctx)
	_, _ = c.Quota(ctx)
	_, _ = c.CostEstimate(ctx, EstimateInput{Instances: []EstimateItem{{VCPU: 2, RAMGB: 4, DiskGB: 20, Count: 1}}, Apps: []EstimateItem{{VCPU: 1, RAMGB: 1}}, Postgres: []EstimateItem{{VCPU: 1, RAMGB: 2, DiskGB: 10, Count: 2}}})
	_, _ = c.PlatformEvents(ctx)

	_, _ = c.CreateTenant(ctx, "Acme", RegionBGCentral1)
	_, _ = c.ListTenants(ctx)
	_, _ = c.TenantCreationQuota(ctx)
	_, _ = c.GetTenant(ctx, "t-1")
	_, _ = c.TenantStatus(ctx, "t-1")
	_ = c.DeleteTenant(ctx, "t-1", "Acme")
	_, _ = c.TenantDeletionBlockers(ctx, "t-1")

	app := AppInput{Name: "web", Metadata: &AppMetadata{Labels: []KeyValue{{Key: "k", Value: "v"}}}, Template: AppTemplate{
		Metadata: &AppTemplateMetadata{Annotations: []KeyValue{{Key: "k", Value: "v"}}},
		Spec: AppSpec{
			ImagePullSecrets: []PullSecret{{Name: "pull"}},
			Volumes:          []AppVolume{{Name: "data", Claim: &ClaimVolume{ClaimName: "data"}}, {Name: "conf", Secret: &SecretVolume{SecretName: "conf", Optional: &yes}}},
			Containers: []AppContainer{{
				Image:        "registry.example.com/web:1",
				Env:          []EnvVar{{Name: "A", Value: &text}, {Name: "B", ValueFrom: &EnvSource{SecretKeyRef: &SecretKeyRef{Name: "s", Key: "k", Optional: &yes}}}},
				Ports:        []ContainerPort{{ContainerPort: 8080, Name: &text}},
				Resources:    &Resources{Requests: &ResourceList{CPU: &text, Memory: &text}, Limits: &ResourceList{CPU: &text}},
				VolumeMounts: []VolumeMount{{Name: "data", MountPath: "/data", ReadOnly: &yes}},
			}},
		},
	}}
	_, _ = c.ListApps(ctx)
	_, _ = c.GetApp(ctx, "web")
	_, _ = c.CreateApp(ctx, app)
	_, _ = c.UpdateApp(ctx, app)
	private := app
	private.Visibility = AppPrivate
	private.Template.Spec.Containers = []AppContainer{{Image: "i", Command: []string{"serve"}, Args: []string{},
		ReadinessProbe: &Probe{Type: ProbeHTTP, Path: &text, Port: &n, InitialDelaySeconds: &n, TimeoutSeconds: &n, PeriodSeconds: &n, SuccessThreshold: &n, FailureThreshold: &n},
		LivenessProbe:  &Probe{Type: ProbeNone}}}
	_, _ = c.UpdateApp(ctx, private)
	_, _ = c.ListAppRevisions(ctx, "web")
	_, _ = c.SetAppTraffic(ctx, "web", []AppTraffic{{Revision: "web-00001", Percent: 90}, {Percent: 10}})
	for _, workload := range []Workload{WorkloadApp, WorkloadWorker, WorkloadScheduledJob} {
		_, _ = c.GetBucketAccess(ctx, workload, "web")
		_, _ = c.EnableBucketAccess(ctx, workload, "web")
		_, _ = c.SetBucketAccess(ctx, workload, "web", []BucketGrant{{Name: "assets", Access: BucketWrite}})
		_, _ = c.DisableBucketAccess(ctx, workload, "web")
	}
	_ = c.DeleteApp(ctx, "web")
	_, _ = c.AppLogs(ctx, "web", LogOptions{Pod: "p", Container: "c", TailLines: 10, SinceSeconds: 60, Previous: true})

	_, _ = c.ListInstances(ctx)
	_, _ = c.GetInstance(ctx, 100)
	_, _ = c.ListInstanceTemplates(ctx)
	_, _ = c.CreateInstance(ctx, CreateInstanceInput{Name: "vm", Template: "1", CPUs: 2, MemoryMB: 2048, Description: &text, RootDiskGB: 20,
		SSHKeyIDs: []string{"k"}, SSHKey: &text, Password: &text, AdditionalVolumes: []InstanceVolume{{SizeGB: 10, Type: DiskSSD}}})
	_, _ = c.CreateInstance(ctx, CreateInstanceInput{Name: "vm", ImageID: 200, CPUs: 2, MemoryMB: 2048})
	_, _ = c.ListInstanceSnapshots(ctx, 100)
	_, _ = c.CreateInstanceSnapshot(ctx, 100, "before", "d", true)
	_, _ = c.RollbackInstanceSnapshot(ctx, 100, "before", true)
	_, _ = c.DeleteInstanceSnapshot(ctx, 100, "before")
	_, _ = c.ListInstanceImages(ctx)
	_, _ = c.CreateInstanceImage(ctx, 100, "golden", "")
	_ = c.DeleteInstanceImage(ctx, 200)
	_ = c.StartInstance(ctx, 100)
	_ = c.StopInstance(ctx, 100)
	_ = c.RebootInstance(ctx, 100)
	_ = c.ResizeInstance(ctx, 100, 4, 4096)
	_ = c.ResizeInstanceDisk(ctx, 100, "scsi0", 40)
	_ = c.DeleteInstance(ctx, 100)

	_, _ = c.ListTasks(ctx)
	rule := FirewallRule{Direction: FirewallIn, Action: FirewallAccept, Protocol: &[]string{FirewallTCP}[0], Source: &text, Dest: &text, DestPorts: &text, SourcePorts: &text, Comment: &text, Enabled: true}
	policy := FirewallDrop
	_, _ = c.GetInstanceFirewall(ctx, 100)
	_, _ = c.SetInstanceFirewallOptions(ctx, 100, FirewallOptions{Enabled: &yes, PolicyIn: &policy, PolicyOut: &policy, Digest: &text})
	_, _ = c.AddFirewallRule(ctx, 100, rule)
	_, _ = c.UpdateFirewallRule(ctx, 100, 0, "abc", rule)
	_, _ = c.DeleteFirewallRule(ctx, 100, 0, "abc")
	_, _ = c.MoveFirewallRule(ctx, 100, 0, 1, "abc")
	schedule := InstanceBackupScheduleInput{InstanceID: 100, Name: "nightly", Schedule: "30 2 * * *", KeepLast: 7, Enabled: true}
	_, _ = c.ListInstanceBackupSchedules(ctx, 100)
	_, _ = c.CreateInstanceBackupSchedule(ctx, schedule)
	_, _ = c.UpdateInstanceBackupSchedule(ctx, "id", schedule)
	_ = c.DeleteInstanceBackupSchedule(ctx, 100, "id")
	_, _ = c.ListInstanceDisks(ctx)
	_ = c.AttachInstanceVolume(ctx, 100, 20)
	_ = c.DetachInstanceVolume(ctx, 100, "scsi1")
	_ = c.DeleteInstanceVolume(ctx, 100, "unused0")
	_ = c.MoveInstanceVolume(ctx, 100, "unused0", 101)

	alert := MetricAlertRuleInput{Name: "cpu", Kind: AlertKindApp, ResourceID: "web", Metric: AlertCPUPercent, Threshold: 90, DurationMinutes: 5, Enabled: true}
	_, _ = c.ListMetricAlertRules(ctx)
	_, _ = c.GetMetricAlertRule(ctx, "id")
	_, _ = c.CreateMetricAlertRule(ctx, alert)
	_, _ = c.UpdateMetricAlertRule(ctx, "id", alert)
	alert.ChannelIDs = []string{"c"}
	_, _ = c.UpdateMetricAlertRule(ctx, "id", alert)
	_ = c.DeleteMetricAlertRule(ctx, "id")
	_, _ = c.ListMetricAlertChannels(ctx)
	_, _ = c.GetMetricAlertChannel(ctx, "c")
	_, _ = c.CreateMetricAlertChannel(ctx, MetricAlertChannelInput{Name: "ops", Type: AlertChannelWebhook, URL: "https://example.com/hook", Secret: "0123456789abcdef", Enabled: true})
	_, _ = c.CreateMetricAlertChannel(ctx, MetricAlertChannelInput{Name: "mail", Type: AlertChannelEmail, Recipients: []string{"ana@example.com"}})
	_, _ = c.UpdateMetricAlertChannel(ctx, "c", MetricAlertChannelUpdate{Name: &text, URL: &text, Secret: &text, Recipients: []string{"ana@example.com"}, Enabled: &yes})
	_ = c.TestMetricAlertChannel(ctx, "c")
	_ = c.DeleteMetricAlertChannel(ctx, "c")

	pg := PostgresClusterInput{Name: "db", Spec: PostgresSpec{Instances: 2, Storage: PostgresStorage{Size: "10Gi"}, Resources: &Resources{Requests: &ResourceList{CPU: &text}}}}
	_, _ = c.ListPostgresClusters(ctx)
	_, _ = c.GetPostgresCluster(ctx, "db")
	_, _ = c.CreatePostgresCluster(ctx, pg)
	_, _ = c.UpdatePostgresCluster(ctx, pg)
	pg.Spec.MajorVersion = &n
	_, _ = c.CreatePostgresCluster(ctx, pg)
	_, _ = c.ListPostgresVersions(ctx)
	_, _ = c.GetPostgresPooling(ctx, "db")
	_, _ = c.SetPostgresPooler(ctx, PostgresPoolerInput{Cluster: "db", Type: PoolerReadOnly, PoolMode: PoolTransaction, PoolSize: 20, Instances: 2})
	_ = c.RemovePostgresPooler(ctx, "db", PoolerReadWrite)
	_ = c.DeletePostgresCluster(ctx, "db", true)
	_, _ = c.ListPostgresDatabases(ctx, "db")
	_, _ = c.CreatePostgresDatabase(ctx, PostgresDatabase{Cluster: "db", Name: "app", Owner: "app", ReclaimPolicy: &text})
	_, _ = c.UpdatePostgresDatabase(ctx, PostgresDatabase{Cluster: "db", Name: "app", Owner: "app"})
	_ = c.DeletePostgresDatabase(ctx, "db", "app")
	_, _ = c.GetPostgresBackups(ctx, "db")
	_, _ = c.EnablePostgresBackups(ctx, "db", "30d")
	_, _ = c.SetPostgresBackupSchedule(ctx, "db", "0 3 * * *", "30d", false)
	_ = c.RemovePostgresBackupSchedule(ctx, "db")
	_, _ = c.BackupPostgresCluster(ctx, "db")
	_, _ = c.RestorePostgresCluster(ctx, RestorePostgresInput{Name: "db2", SourceCluster: "db", Backup: &text, TargetTime: &text, Instances: &n})

	_, _ = c.ListBuckets(ctx)
	_, _ = c.CreateBucket(ctx, "assets")
	_, _ = c.CreateBucketWithObjectLock(ctx, "audit", BucketObjectLock{DefaultRetentionDays: &n})
	_, _ = c.GetBucketSettings(ctx, "assets")
	_, _ = c.SetBucketVersioning(ctx, "assets", true)
	_, _ = c.SetBucketPublicRead(ctx, "assets", true)
	_, _ = c.SetBucketLifecycleRules(ctx, "assets", []BucketLifecycleRule{{Prefix: "tmp/", ExpireAfterDays: &n, ExpireOldVersionsAfterDays: &n, AbortUploadsAfterDays: &n}})
	_, _ = c.SetBucketLifecycleRules(ctx, "assets", nil)
	_, _ = c.SetBucketCORSRules(ctx, "assets", []BucketCORSRule{{AllowedOrigins: []string{"*"}, AllowedMethods: []string{"GET"}, AllowedHeaders: []string{"*"}, ExposedHeaders: []string{"etag"}, MaxAgeSeconds: &n}})
	_, _ = c.SetBucketDefaultRetention(ctx, "audit", 30)
	_, _ = c.SetBucketDefaultRetention(ctx, "audit", 0)
	_ = c.DeleteBucket(ctx, "assets")
	_, _ = c.ObjectStorageInfo(ctx)
	_, _ = c.ListStorageKeys(ctx)
	_, _ = c.CreateStorageKey(ctx, "ci")
	_, _ = c.CreateScopedStorageKey(ctx, "ci", []BucketGrant{{Name: "assets", Access: BucketRead}})
	_ = c.DeleteStorageKey(ctx, "ci")
	_, _ = c.ListBucketNotifications(ctx, "assets")
	_, _ = c.CreateBucketNotification(ctx, BucketNotificationInput{Bucket: "assets", Events: []string{"CREATED"}, KeyPrefix: "in/", KeySuffix: ".jpg", Queue: "uploads"})
	_, _ = c.CreateBucketNotification(ctx, BucketNotificationInput{Bucket: "assets", Events: []string{"CREATED"}, Topic: "files", RoutingKey: "uploaded"})
	_ = c.DeleteBucketNotification(ctx, "assets", "id")

	_, _ = c.QueuesInfo(ctx)
	_, _ = c.ListQueues(ctx)
	_, _ = c.GetQueue(ctx, "orders")
	_, _ = c.CreateQueue(ctx, "orders")
	_ = c.PurgeQueue(ctx, "orders")
	_ = c.DeleteQueue(ctx, "orders")
	_, _ = c.ListTopics(ctx)
	_, _ = c.CreateTopic(ctx, "events")
	_ = c.DeleteTopic(ctx, "events")
	_, _ = c.ListSubscriptions(ctx, "events")
	_, _ = c.SubscribeQueue(ctx, "events", "orders", "order.*")
	_ = c.DeleteSubscription(ctx, "id")
	_, _ = c.ListQueueCredentials(ctx)
	_, _ = c.CreateQueueCredential(ctx, "worker")
	_ = c.DeleteQueueCredential(ctx, "worker")

	enabled := true
	_, _ = c.ListWebhooks(ctx)
	_, _ = c.GetWebhook(ctx, "hook")
	_, _ = c.CreateWebhook(ctx, WebhookInput{Name: "hook", Topic: "events", Filter: "order.*", URL: "https://example.com/hook", Secret: "s"})
	_, _ = c.CreateWebhook(ctx, WebhookInput{Name: "hook", Queue: "orders", URL: "https://example.com/hook"})
	_, _ = c.UpdateWebhook(ctx, "hook", WebhookUpdate{URL: &text, Secret: &text, Headers: map[string]string{"a": "b"}, ReplaceHeaders: true, Enabled: &enabled})
	_ = c.ResumeWebhook(ctx, "hook")
	_ = c.DeleteWebhook(ctx, "hook")
	_, _ = c.ListScheduledMessages(ctx)
	_, _ = c.GetScheduledMessage(ctx, "tick")
	message := ScheduledMessageInput{Name: "tick", Schedule: "*/5 * * * *", Queue: "orders", Body: "{}", ContentType: "application/json", Enabled: true}
	_, _ = c.CreateScheduledMessage(ctx, message)
	message.Queue, message.Topic, message.RoutingKey = "", "events", "tick"
	_, _ = c.UpdateScheduledMessage(ctx, message)
	_ = c.RunScheduledMessage(ctx, "tick")
	_ = c.DeleteScheduledMessage(ctx, "tick")

	job := ScheduledJobInput{Name: "report", Image: "registry.example.com/report:1", Command: []string{"run"}, Args: []string{"--all"},
		Env: []JobEnv{{Name: "A", Value: "b"}}, ImagePullSecrets: []string{"pull"}, CPU: 0.5, MemoryMB: 256}
	worker := WorkerInput{Name: "w", Image: "i", Command: []string{"c"}, Args: []string{"a"}, Env: []WorkerEnv{{Name: "A", Value: &text}, {Name: "B", SecretName: "s", SecretKey: "k"}},
		ImagePullSecrets: []string{"pull"}, CPU: 0.5, MemoryMB: 256, Replicas: &n,
		HealthCheck: &WorkerHealthCheckInput{Command: []string{"c"}, IntervalSeconds: &n, TimeoutSeconds: &n, FailureThreshold: &n, StartDelaySeconds: &n}}
	_, _ = c.GetWorkerOptions(ctx)
	_, _ = c.ListWorkers(ctx)
	_, _ = c.GetWorker(ctx, "w")
	_, _ = c.CreateWorker(ctx, worker)
	_, _ = c.UpdateWorker(ctx, worker)
	_, _ = c.SetWorkerPaused(ctx, "w", true)
	_, _ = c.RestartWorker(ctx, "w")
	_, _ = c.WorkerLogs(ctx, "w", LogOptions{Pod: "p", TailLines: 10, SinceSeconds: 60, Previous: true})
	_ = c.DeleteWorker(ctx, "w")

	_, _ = c.GetCacheOptions(ctx)
	_, _ = c.ListCaches(ctx)
	_, _ = c.GetCache(ctx, "c")
	_, _ = c.GetCacheMemory(ctx, "c")
	_, _ = c.CreateCache(ctx, CacheInput{Name: "c", MajorVersion: 9, MemoryMB: 512, EvictionPolicy: EvictVolatileTTL, Persistent: true, DiskGB: 10})
	_, _ = c.UpdateCache(ctx, CacheUpdate{Name: "c", MemoryMB: 1024, EvictionPolicy: EvictNothing})
	_, _ = c.RestartCache(ctx, "c")
	_, _ = c.RotateCachePassword(ctx, "c")
	_ = c.DeleteCache(ctx, "c")

	_, _ = c.ListScheduledJobs(ctx)
	_, _ = c.GetScheduledJob(ctx, "report")
	_, _ = c.CreateScheduledJob(ctx, job)
	_, _ = c.UpdateScheduledJob(ctx, job)
	_ = c.SetScheduledJobSuspended(ctx, "report", true)
	_, _ = c.RunScheduledJob(ctx, "report")
	_, _ = c.ListScheduledJobRuns(ctx, "report", 5)
	_, _ = c.ScheduledJobLogs(ctx, "report", "run-1", LogOptions{Pod: "p", TailLines: 10, SinceSeconds: 60})
	_ = c.DeleteScheduledJob(ctx, "report")

	_, _ = c.ExternalServicesPage(ctx, ListOptions{Limit: 10, Skip: 10, Search: "a", Sort: "name", Descending: true})
	_, _ = c.GetExternalService(ctx, "vm")
	_, _ = c.CreateExternalService(ctx, ExternalService{Name: "vm", ExternalName: "vm.example.com", Ports: []ServicePort{{Name: &text, Port: 80, TargetPort: 8080, Protocol: "TCP"}}})
	_ = c.DeleteExternalService(ctx, "vm")
	_, _ = c.IngressRoutesPage(ctx, ListOptions{Limit: 10})
	_, _ = c.GetIngressRoute(ctx, "shop")
	_, _ = c.CreateIngressRoute(ctx, IngressRoute{Name: "shop", EntryPoints: []string{"e"}, CertResolver: &text,
		Routes: []RouteRule{{Match: "Host(`shop.example.com`)", Middlewares: []string{"auth"}, Services: []RouteService{{Name: "vm", Port: 80, Scheme: &text}}}}})
	_ = c.DeleteIngressRoute(ctx, "shop")
	_, _ = c.MiddlewaresPage(ctx, ListOptions{Limit: 10})
	_, _ = c.GetMiddleware(ctx, "auth")
	_, _ = c.CreateMiddleware(ctx, Middleware{Name: "auth", Type: MiddlewareBasicAuth, BasicAuth: &BasicAuth{Username: "u", Password: "p"}})
	_, _ = c.CreateMiddleware(ctx, Middleware{Name: "r", Type: MiddlewareRedirectRegex, RedirectRegex: &RedirectRegex{Regex: "a", Replacement: "b", Permanent: true}})
	_, _ = c.CreateMiddleware(ctx, Middleware{Name: "s", Type: MiddlewareRedirectScheme, RedirectScheme: &RedirectScheme{Scheme: "https", Port: &text}})
	_, _ = c.CreateMiddleware(ctx, Middleware{Name: "p", Type: MiddlewareStripPrefix, StripPrefix: &StripPrefix{Prefixes: []string{"/api"}}})
	_, _ = c.CreateMiddleware(ctx, Middleware{Name: "office", Type: MiddlewareIPAllowList, IPAllowList: &IPAllowList{SourceRanges: []string{"198.51.100.0/24"}}})
	_, _ = c.CreateMiddleware(ctx, Middleware{Name: "slow", Type: MiddlewareRateLimit, RateLimit: &RateLimit{Average: 10, PeriodSeconds: 60, Burst: 20}})
	frame := "DENY"
	_, _ = c.CreateMiddleware(ctx, Middleware{Name: "h", Type: MiddlewareHeaders, Headers: &Headers{Request: []Header{{Name: "X-A", Value: "b"}}, Response: []Header{{Name: "Server"}},
		CORS:     &CORS{AllowOrigins: []string{"https://www.example.com"}, AllowMethods: []string{"GET"}, AllowHeaders: []string{"x"}, ExposeHeaders: []string{"y"}, AllowCredentials: true, MaxAgeSeconds: &n},
		Security: &SecurityHeaders{HSTSSeconds: 31536000, HSTSIncludeSubdomains: true, HSTSPreload: true, FrameOptions: &frame, ContentTypeNosniff: true, ReferrerPolicy: &text, ContentSecurityPolicy: &text, PermissionsPolicy: &text}}})
	_, _ = c.CreateMiddleware(ctx, Middleware{Name: "gz", Type: MiddlewareCompress, Compress: &Compress{MinResponseBodyBytes: &n}})
	_ = c.DeleteMiddleware(ctx, "auth")

	_, _ = c.DNSAvailable(ctx)
	_, _ = c.ListDNSZones(ctx)
	_, _ = c.ListDNSRecords(ctx, "example.com")
	_, _ = c.GetDNSRecord(ctx, "id")
	_, _ = c.CreateDNSRecord(ctx, "example.com", "shop.example.com", DNSRecordCNAME, "edge.example.net")
	_, _ = c.CreateDNSRecordWith(ctx, CreateDNSRecordInput{Zone: "example.com", Name: "www.example.com", Type: DNSRecordA, Content: "198.51.100.10", TTL: 300})
	_, _ = c.UpdateDNSRecord(ctx, "id", "other.example.net")
	_ = c.DeleteDNSRecord(ctx, "id")
	_, _ = c.GetDNSZone(ctx, "example.com")
	_, _ = c.CreateDNSZone(ctx, "example.com")
	_ = c.DeleteDNSZone(ctx, "example.com")

	_, _ = c.ExposuresAvailable(ctx)
	_, _ = c.ExposureAppTargetsAvailable(ctx)
	_, _ = c.ExposeHost(ctx, ExposeHostInput{Host: "www.example.com", Target: ExposureTarget{App: "web"}})
	_, _ = c.ExposuresPage(ctx, "team", ListOptions{Limit: 10, Search: "shop"})
	_, _ = c.ListExposures(ctx, "")
	_, _ = c.GetExposure(ctx, "shop.example.com", "team")
	_, _ = c.ExposeHost(ctx, ExposeHostInput{Host: "shop.example.com", Target: ExposureTarget{Address: "198.51.100.10", Port: 443, Scheme: ExposureHTTPS},
		TLS: ExposureTLSAuto, BasicAuth: &ExposureBasicAuth{Username: "u", Password: "password"}, Replace: true, Namespace: "team", Proxied: &yes, TakeOver: true})
	_, _ = c.ExposeHost(ctx, ExposeHostInput{Host: "shop.example.com", Target: ExposureTarget{Address: "198.51.100.10", Port: 80, Scheme: ExposureHTTP}, RemoveBasicAuth: true})
	_ = c.UnexposeHost(ctx, "shop.example.com", "team")
	_, _ = c.DomainsAvailable(ctx)
	_, _ = c.ListDomains(ctx)
	_, _ = c.RegisterDomain(ctx, "example.com")
	_, _ = c.VerifyDomain(ctx, "example.com")
	_ = c.RemoveDomain(ctx, "example.com")

	_, _ = c.RegistriesPage(ctx, ListOptions{Limit: 10})
	_, _ = c.GetRegistry(ctx, "images")
	_, _ = c.CreateRegistry(ctx, "images")
	_, _ = c.IssueRegistryCredentials(ctx, "images", true, time.Hour)
	_ = c.DeleteRegistry(ctx, "images")
	_, _ = c.ListSecrets(ctx)
	_, _ = c.GetSecret(ctx, "conf")
	_, _ = c.CreateSecret(ctx, "conf", map[string]string{"a": "b"})
	_, _ = c.UpdateSecret(ctx, "conf", map[string]string{"a": "c"})
	_ = c.DeleteSecret(ctx, "conf")
	_, _ = c.ListSSHKeys(ctx)
	_, _ = c.GetSSHKey(ctx, "id")
	_, _ = c.AddSSHKey(ctx, "laptop", "ssh-ed25519 AAAA")
	_, _ = c.RenameSSHKey(ctx, "id", "desk")
	_ = c.DeleteSSHKey(ctx, "id")
	_, _ = c.AddPersonalSSHKey(ctx, "laptop", "ssh-ed25519 AAAA")
	_, _ = c.RenamePersonalSSHKey(ctx, "id", "desk")
	_ = c.DeletePersonalSSHKey(ctx, "id")
	_, _ = c.ListVolumes(ctx)
	_, _ = c.CreateVolume(ctx, "data", 10)
	_ = c.DeleteVolume(ctx, "data")
	_, _ = c.CreateVPC(ctx, "main", "198.51.100.0/24")

	_, _ = c.ListServiceAccounts(ctx)
	_, _ = c.CreateServiceAccount(ctx, "ci", time.Now().Add(time.Hour))
	_, _ = c.RotateServiceAccountSecret(ctx, "id")
	_, _ = c.SetServiceAccountActive(ctx, "id", false)
	_ = c.DeleteServiceAccount(ctx, "id")
	roles, permissions, restricted := []string{"viewer"}, []string{"apps.read"}, true
	scoped := []ScopedAccess{{ResourceType: "queue", Selector: Selector{Names: []string{"orders"}, Prefixes: []string{"o-"}, Labels: []KeyValue{{Key: "team", Value: "a"}}}, Roles: roles, Permissions: permissions}}
	_, _ = c.ListPrincipals(ctx, "apps.read")
	_, _ = c.SetPrincipalAccess(ctx, AccessInput{Username: "ci", Roles: &roles, Permissions: &permissions, Scoped: &scoped, Restricted: &restricted})
	_, _ = c.GrantPermissions(ctx, "ci", permissions)
	_, _ = c.RevokePermissions(ctx, "ci", permissions)
	_, _ = c.ListResourceTypes(ctx)
	role := Role{Name: "deployer", Description: "d", Permissions: permissions}
	_, _ = c.ListRoles(ctx)
	_ = c.CreateRole(ctx, role)
	_ = c.UpdateRole(ctx, role)
	_ = c.DeleteRole(ctx, "deployer")
	_, _ = c.GetResourceLabels(ctx, "queue", "orders")
	_ = c.SetResourceLabels(ctx, "queue", "orders", map[string]string{"team": "a"})

	pool := NodePool{Name: "workers", Replicas: 2, VCPU: 2, RAMGB: 4, DiskGB: 40}
	_, _ = c.ListKubernetesClusters(ctx)
	_, _ = c.GetKubernetesCluster(ctx, "k")
	_, _ = c.GetKubernetesOptions(ctx)
	_, _ = c.CreateKubernetesCluster(ctx, KubernetesClusterInput{Name: "k", Version: "v1", Pools: []NodePool{pool}})
	bounds := &PoolAutoscaling{MinReplicas: 1, MaxReplicas: 5}
	_, _ = c.CreateKubernetesCluster(ctx, KubernetesClusterInput{Name: "k", ControlPlane: &ControlPlane{Replicas: 3, VCPU: 2, RAMGB: 4, DiskGB: 30},
		Pools: []NodePool{{Name: "burst", Replicas: 1, VCPU: 2, RAMGB: 4, DiskGB: 40, Autoscaling: bounds}}})
	_, _ = c.SetNodePoolAutoscaling(ctx, "k", "burst", bounds)
	_, _ = c.SetNodePoolAutoscaling(ctx, "k", "burst", nil)
	_, _ = c.ScaleNodePool(ctx, "k", "workers", 3)
	_, _ = c.AddNodePool(ctx, "k", pool)
	_, _ = c.RemoveNodePool(ctx, "k", "workers")
	_, _ = c.UpgradeKubernetesCluster(ctx, "k", "v2")
	_, _ = c.Kubeconfig(ctx, "k", KubeconfigSession)
	_, _ = c.ClusterKubeconfig(ctx, "k")
	_, _ = c.ClusterToken(ctx, "k", 600)
	_ = c.DeleteKubernetesCluster(ctx, "k")

	_, _ = c.ListAIModels(ctx)
	_, _ = c.GetAIModel(ctx, "qwen3:8b")
	_, _ = c.ListAIAPIKeys(ctx)
	_, _ = c.CreateAIAPIKey(ctx, AIAPIKeyInput{Name: "ci", Models: []string{"qwen3"}, ExpiresAt: time.Now().Add(time.Hour)})
	_, _ = c.CreateAIAPIKey(ctx, AIAPIKeyInput{Name: "ci", MonthlyTokenLimit: 1000})
	_, _ = c.SetAIAPIKeyTokenLimit(ctx, "abc", 2000)
	_, _ = c.SetAIAPIKeyTokenLimit(ctx, "abc", 0)
	_, _ = c.ListAIModelTokenLimits(ctx)
	_, _ = c.SetAIModelTokenLimit(ctx, "qwen3", 0)
	_, _ = c.RemoveAIModelTokenLimit(ctx, "qwen3")
	_ = c.RevokeAIAPIKey(ctx, "abc")

	_, _ = c.ListQuotaChanges(ctx)
	_, _ = c.PreviewQuotaChange(ctx, "queues", 30)
	_, _ = c.RequestQuotaChange(ctx, "queues", 30, "One per shop")
	_, _ = c.WithdrawQuotaChange(ctx, "id")

	_, _ = c.ListMarketplaceApps(ctx)
	_, _ = c.ListMarketplaceInstances(ctx)
	_, _ = c.GetMarketplaceInstance(ctx, "abcdefgh")
	_, _ = c.InstallMarketplaceApp(ctx, MarketplaceInstallInput{App: "files", Plan: "small", AdminEmail: "ana@example.com", Slug: "acme-files"})
	_, _ = c.ChangeMarketplacePlan(ctx, "abcdefgh", "large")
	_, _ = c.AttachMarketplaceDomain(ctx, "abcdefgh", "files.example.com")
	_, _ = c.DetachMarketplaceDomain(ctx, "abcdefgh", "files.example.com")
	_, _ = c.TerminateMarketplaceInstance(ctx, "abcdefgh")
	_, _ = c.RestoreMarketplaceInstance(ctx, "abcdefgh")
	_, _ = c.WaitForTask(ctx, "task", time.Millisecond)
}
