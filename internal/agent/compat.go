package agent

import (
	"github.com/prorok210/waygate/internal/agent/metrics"
	"github.com/prorok210/waygate/internal/agent/mirror"
	"github.com/prorok210/waygate/internal/agent/safeio"
	"github.com/prorok210/waygate/internal/agent/selfupdate"
	"github.com/prorok210/waygate/internal/agent/supervisor"
)

// Re-exports for safeio (symlink-safe file I/O, address/probe validation, diagnostic sanitization).
const (
	DefaultListenAddr   = safeio.DefaultListenAddr
	DefaultXrayGRPCAddr = safeio.DefaultXrayGRPCAddr

	dirMode      = safeio.DirMode
	fileMode     = safeio.FileMode
	openNoFollow = safeio.OpenNoFollow
	openNonBlock = safeio.OpenNonBlock
)

var (
	ErrSymlink             = safeio.ErrSymlink
	ErrInvalidPath         = safeio.ErrInvalidPath
	ErrInsecurePermissions = safeio.ErrInsecurePermissions
	ErrInvalidListenAddr   = safeio.ErrInvalidListenAddr
	ErrInvalidLoopbackAddr = safeio.ErrInvalidLoopbackAddr
	ErrInvalidProbeURL     = safeio.ErrInvalidProbeURL

	ReadRegularFileNoSymlink = safeio.ReadRegularFileNoSymlink
	ReadSecretFileNoSymlink  = safeio.ReadSecretFileNoSymlink
	ValidateListenAddr       = safeio.ValidateListenAddr
	ValidateLoopbackAddr     = safeio.ValidateLoopbackAddr
	ValidateProbeURL         = safeio.ValidateProbeURL
	SanitizeText             = safeio.SanitizeText
	SanitizeError            = safeio.SanitizeError

	isSymlinkOpenErr              = safeio.IsSymlinkOpenErr
	checkNoHardLinks              = safeio.CheckNoHardLinks
	readFileNoSymlinkWithMaxPerm  = safeio.ReadFileNoSymlinkWithMaxPerm
	validateFilePath              = safeio.ValidateFilePath
	validateDirPath               = safeio.ValidateDirPath
	buildRandomTempPath           = safeio.BuildRandomTempPath
	writeTempFileWithMode         = safeio.WriteTempFileWithMode
	atomicSwapFile                = safeio.AtomicSwapFile
	writeFileAtomic0600           = safeio.WriteFileAtomic0600
	writeFileAtomicWithMode       = safeio.WriteFileAtomicWithMode
	mkdirTemp0700                 = safeio.MkdirTemp0700
	checkNoSymlinkPath            = safeio.CheckNoSymlinkPath
	ensureDirNoSymlink            = safeio.EnsureDirNoSymlink
	ensureDirNoSymlinkWithMaxPerm = safeio.EnsureDirNoSymlinkWithMaxPerm
	chmodDirNoFollow              = safeio.ChmodDirNoFollow
	verifyPrivateLeafDir          = safeio.VerifyPrivateLeafDir
	splitPathComponents           = safeio.SplitPathComponents
	isAllowedDarwinSystemSymlink  = safeio.IsAllowedDarwinSystemSymlink
	syncDirBestEffort             = safeio.SyncDirBestEffort
	parseStrictPort               = safeio.ParseStrictPort
	isAllowedPublicProbeIP        = safeio.IsAllowedPublicProbeIP
	containsControl               = safeio.ContainsControl
	validatePublicProbeHost       = safeio.ValidatePublicProbeHost
	validatePublicFQDN            = safeio.ValidatePublicFQDN
	isValidHostLabelChar          = safeio.IsValidHostLabelChar
)

// Re-exports for metrics (host sysmetrics and hostinfo collectors).
type (
	DiskStatFunc        = metrics.DiskStatFunc
	SysMetricsConfig    = metrics.SysMetricsConfig
	SysMetricsCollector = metrics.SysMetricsCollector
	HostPublicIPs       = metrics.HostPublicIPs
	HostInfoCollector   = metrics.HostInfoCollector
	NetInterfaceRaw     = metrics.NetInterfaceRaw
	HostInfoConfig      = metrics.HostInfoConfig
	publicIPDetector    = metrics.PublicIPDetector
)

var (
	NewSysMetricsCollector = metrics.NewSysMetricsCollector
	NewHostInfoCollector   = metrics.NewHostInfoCollector
	DetectHostPublicIPs    = metrics.DetectHostPublicIPs
)

// Re-exports for selfupdate (verified atomic waygate-agent binary updates).
const (
	defaultSelfUpdateTimeout      = selfupdate.DefaultTimeout
	defaultSelfUpdateRestartDelay = selfupdate.DefaultRestartDelay
)

type (
	SelfUpdaterConfig = selfupdate.SelfUpdaterConfig
	SelfUpdater       = selfupdate.SelfUpdater
	SelfUpdateOptions = selfupdate.Options
)

var (
	ErrSelfUpdateInvalidRequest   = selfupdate.ErrSelfUpdateInvalidRequest
	ErrSelfUpdateInProgress       = selfupdate.ErrSelfUpdateInProgress
	ErrSelfUpdateSHA256Mismatch   = selfupdate.ErrSelfUpdateSHA256Mismatch
	ErrSelfUpdateTooLarge         = selfupdate.ErrSelfUpdateTooLarge
	ErrSelfUpdateNotWritable      = selfupdate.ErrSelfUpdateNotWritable
	ErrSelfUpdatePlatformMismatch = selfupdate.ErrSelfUpdatePlatformMismatch
	ErrSelfUpdateSmokeFailed      = selfupdate.ErrSelfUpdateSmokeFailed

	NewSelfUpdater = selfupdate.NewSelfUpdater
)

// Re-exports for mirror (agent-side HTTPS subscription mirror listeners and stale cache).
const (
	DefaultMirrorCacheStaleTTL   = mirror.DefaultMirrorCacheStaleTTL
	MinMirrorCacheStaleTTL       = mirror.MinMirrorCacheStaleTTL
	MaxMirrorCacheStaleTTL       = mirror.MaxMirrorCacheStaleTTL
	DefaultMirrorCacheMaxEntries = mirror.DefaultMirrorCacheMaxEntries
	MaxMirrorCacheMaxEntries     = mirror.MaxMirrorCacheMaxEntries
	DefaultMirrorCacheMaxBytes   = mirror.DefaultMirrorCacheMaxBytes
	MinMirrorCacheMaxBytes       = mirror.MinMirrorCacheMaxBytes
	MaxMirrorCacheMaxBytes       = mirror.MaxMirrorCacheMaxBytes
	HeaderMirrorCache            = mirror.HeaderMirrorCache
	MirrorCacheStatusStale       = mirror.MirrorCacheStatusStale
)

type (
	MirrorDialFunc         = mirror.DialFunc
	MirrorServerConfig     = mirror.ServerConfig
	MirrorServer           = mirror.Server
	MirrorStaleCacheConfig = mirror.StaleCacheConfig
)

var (
	ErrMirrorValidation   = mirror.ErrMirrorValidation
	ErrMirrorBind         = mirror.ErrMirrorBind
	NewMirrorServer       = mirror.NewMirrorServer
	CanBindPrivilegedPort = mirror.CanBindPrivilegedPort
)

// Re-exports for supervisor (embedded proxy-core process lifecycle manager).
type (
	ProcessSupervisorConfig = supervisor.ProcessSupervisorConfig
	CoreProcessSpec         = supervisor.CoreProcessSpec
	ProcessSupervisor       = supervisor.ProcessSupervisor
)

var (
	NewProcessSupervisor = supervisor.NewProcessSupervisor
	buildCoreChildEnv    = supervisor.BuildCoreChildEnv
)
