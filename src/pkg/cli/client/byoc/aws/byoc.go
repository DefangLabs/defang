package aws

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/DefangLabs/defang/src/pkg"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/cli/client/byoc"
	"github.com/DefangLabs/defang/src/pkg/cli/client/byoc/state"
	"github.com/DefangLabs/defang/src/pkg/cli/compose"
	"github.com/DefangLabs/defang/src/pkg/clouds/aws"
	awscodebuild "github.com/DefangLabs/defang/src/pkg/clouds/aws/codebuild"
	"github.com/DefangLabs/defang/src/pkg/clouds/aws/codebuild/cfn"
	"github.com/DefangLabs/defang/src/pkg/clouds/aws/cw"
	"github.com/DefangLabs/defang/src/pkg/dns"
	"github.com/DefangLabs/defang/src/pkg/dockerhub"
	"github.com/DefangLabs/defang/src/pkg/http"
	"github.com/DefangLabs/defang/src/pkg/logs"
	"github.com/DefangLabs/defang/src/pkg/stackpath"
	"github.com/DefangLabs/defang/src/pkg/term"
	"github.com/DefangLabs/defang/src/pkg/timeutils"
	"github.com/DefangLabs/defang/src/pkg/tokenstore"
	"github.com/DefangLabs/defang/src/pkg/track"
	"github.com/DefangLabs/defang/src/pkg/types"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	cwTypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	"github.com/aws/aws-sdk-go-v2/service/route53"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"google.golang.org/protobuf/proto"
)

type Config = awssdk.Config

type ByocAws struct {
	*byoc.ByocBaseClient

	driver       *cfn.AwsCfn // TODO: ecs is stateful, contains the output of the cd cfn stack after SetUpCD
	fabricClient dns.FabricResolverClient

	cdEtag    types.ETag
	cdStart   time.Time
	cdBuildId awscodebuild.BuildID // for GetDeploymentStatus

	needDockerHubCreds bool
}

var _ client.Provider = (*ByocAws)(nil)

type ErrMissingAwsCreds struct {
	err error
}

func (e ErrMissingAwsCreds) Error() string {
	return "Could not authenticate to the AWS service. Please check your AWS credentials and try again. (https://s.defang.io/aws-setup)"
}

func (e ErrMissingAwsCreds) Unwrap() error {
	return e.err
}

type ErrMissingAwsRegion struct {
	err error
}

func (e ErrMissingAwsRegion) Error() string {
	return e.err.Error() + " (https://s.defang.io/aws#region)"
}

func (e ErrMissingAwsRegion) Unwrap() error {
	return e.err
}

func AnnotateAwsError(err error) error {
	if err == nil {
		return nil
	}
	term.Debug("AWS error:", err)
	if strings.Contains(err.Error(), "missing AWS region:") {
		return ErrMissingAwsRegion{err}
	}
	if cerr := new(aws.ErrNoSuchKey); errors.As(err, &cerr) {
		return connect.NewError(connect.CodeNotFound, err)
	}
	if cerr := new(aws.ErrParameterNotFound); errors.As(err, &cerr) {
		return connect.NewError(connect.CodeNotFound, err)
	}
	if cerr := new(smithy.OperationError); errors.As(err, &cerr) {
		// Auth can fail for many reasons: ec2imds not available, timeout, no profile, etc. so only check for top-level STS error
		if cerr.ServiceID == "STS" {
			return ErrMissingAwsCreds{cerr}
		}
		return cerr.Err
	}
	if cerr := new(cwTypes.SessionStreamingException); errors.As(err, &cerr) {
		return connect.NewError(connect.CodeInternal, err)
	}
	return err
}

func NewByocProvider(ctx context.Context, tenantName types.TenantLabel, stack string, fabricClient dns.FabricResolverClient) *ByocAws {
	if awsProfileName := os.Getenv("AWS_PROFILE"); awsProfileName != "" {
		AWSAccessKeyID := os.Getenv("AWS_ACCESS_KEY_ID")
		AWSSecretAccessKey := os.Getenv("AWS_SECRET_ACCESS_KEY")
		switch {
		case AWSAccessKeyID != "" && AWSSecretAccessKey != "":
			term.Warnf("Both AWS_ACCESS_KEY_ID/AWS_SECRET_ACCESS_KEY and AWS_PROFILE (%q) are set; access keys take precedence and AWS_PROFILE will be ignored", awsProfileName)
		case AWSAccessKeyID != "" && AWSSecretAccessKey == "":
			term.Warnf("Partial credentials found in env, missing: AWS_SECRET_ACCESS_KEY; using AWS_PROFILE (%q) instead", awsProfileName)
		case AWSAccessKeyID == "" && AWSSecretAccessKey != "":
			term.Warnf("Partial credentials found in env, missing: AWS_ACCESS_KEY_ID; using AWS_PROFILE (%q) instead", awsProfileName)
		}
	}

	b := &ByocAws{
		driver:       cfn.New(byoc.CdTaskPrefix, aws.Region("")), // default region
		fabricClient: fabricClient,
	}
	b.ByocBaseClient = byoc.NewByocBaseClient(tenantName, b, stack)

	b.driver.TokenStore = &tokenstore.LocalDirTokenStore{Dir: filepath.Join(client.StateDir, "providers", "aws")}
	b.driver.ExistingBucket = os.Getenv("DEFANG_CD_BUCKET") // adopt an existing CD bucket; `cd install --bucket` overrides
	return b
}

func (b *ByocAws) Authenticate(ctx context.Context, interactive bool) error {
	return b.driver.Authenticate(ctx, interactive)
}

func (b *ByocAws) PrintCloudFormationTemplate() ([]byte, error) {
	template, err := cfn.CreateTemplate(byoc.CdTaskPrefix, "")
	if err != nil {
		return nil, err
	}
	return template.YAML()
}

// SetCDBucket makes the CD stack adopt an existing S3 bucket for deployment state
// instead of creating a new one. Must be called before SetUpCD. Used by the
// explicit `defang cd install --bucket` flag.
func (b *ByocAws) SetCDBucket(name string) {
	b.driver.ExistingBucket = name
}

func (b *ByocAws) SetUpCD(ctx context.Context, force bool) error {
	if b.SetupDone {
		return nil
	}

	term.Debugf("Using CD image: %q", b.CDImage)

	_, err := b.driver.SetUp(ctx, force)
	if err != nil {
		return AnnotateAwsError(err)
	}

	b.SetupDone = true
	return nil
}

func (*ByocAws) Driver() string {
	return "codebuild"
}

func (b *ByocAws) GetDeploymentStatus(ctx context.Context) (bool, error) {
	cfg, err := b.driver.LoadConfig(ctx)
	if err != nil {
		return false, AnnotateAwsError(err)
	}
	done, err := awscodebuild.GetBuildStatus(ctx, cfg, b.cdBuildId)
	if err != nil {
		if buildErr := new(awscodebuild.BuildFailure); errors.As(err, buildErr) {
			return done, client.ErrDeploymentFailed{Message: buildErr.Error()}
		}
		return done, AnnotateAwsError(err)
	}
	return done, nil
}

func (b *ByocAws) Deploy(ctx context.Context, req *client.DeployRequest) (*client.DeployResponse, error) {
	return b.deploy(ctx, req, "up")
}

func (b *ByocAws) Preview(ctx context.Context, req *client.DeployRequest) (*client.DeployResponse, error) {
	return b.deploy(ctx, req, "preview")
}

// s3PayloadURI rewrites a virtual-hosted-style S3 URL (bucket.s3.region.amazonaws.com/key)
// into s3://bucket/key. cd's fetchPayload only authenticates s3:// URIs, via the deploy
// container's ambient AWS credentials; a bare https:// GET is unsigned, so a private bucket
// 403s it. Mirrors the gs:// rewrite in gcp/byoc.go for the same reason. Non-S3 URLs (or ones
// that fail to parse) pass through unchanged.
func s3PayloadURI(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	bucket, rest, ok := strings.Cut(u.Host, ".s3.")
	if !ok || !strings.HasSuffix(rest, "amazonaws.com") {
		return rawURL
	}
	return "s3://" + bucket + u.Path
}

func (b *ByocAws) deploy(ctx context.Context, req *client.DeployRequest, cmd string) (*client.DeployResponse, error) {
	cfg, err := b.driver.LoadConfig(ctx)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}

	// If multiple Compose files were provided, req.Compose is the merged representation of all the files
	project, err := compose.LoadFromContent(ctx, req.Compose, "")
	if err != nil {
		return nil, err
	}

	if err := b.SetUpCD(ctx, false); err != nil {
		return nil, err
	}

	quotaClient = NewServiceQuotasClient(cfg)
	if err = validateGPUResources(ctx, project); err != nil {
		return nil, err
	}

	etag := types.NewEtag()
	serviceInfos, err := b.GetServiceInfos(ctx, project.Name, req.DelegateDomain, etag, project.Services)
	if err != nil {
		return nil, err
	}

	data, err := proto.Marshal(&defangv1.ProjectUpdate{
		CdVersion:     b.CDImage,
		Compose:       req.Compose,
		Etag:          etag,
		Mode:          req.Mode,
		PulumiVersion: b.PulumiVersion,
		Services:      serviceInfos,
		Recipe:        req.Recipe,
	})
	if err != nil {
		return nil, err
	}

	var payloadString string
	if len(data) < 1000 {
		// Small payloads can be sent as base64-encoded command-line argument
		payloadString = base64.StdEncoding.EncodeToString(data)
		// TODO: consider making this a proper Data URL: "data:application/protobuf;base64,abcd…"
	} else {
		payloadUrl, err := b.driver.CreateUploadURL(ctx, byoc.UploadPrefix, etag)
		if err != nil {
			return nil, err
		}

		// Do an HTTP PUT to the generated URL
		resp, err := http.Put(ctx, payloadUrl, "application/protobuf", bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("unexpected status code during upload: %s", resp.Status)
		}
		payloadString = s3PayloadURI(http.RemoveQueryParam(payloadUrl))
	}

	cdCmd := cdCommand{
		command:         []string{cmd, payloadString},
		delegateDomain:  req.DelegateDomain,
		delegationSetId: req.DelegationSetId,
		etag:            etag,
		mode:            req.Mode,
		project:         project.Name,
		statesUrl:       req.StatesUrl,
		eventsUrl:       req.EventsUrl,
		ttl:             req.TTL,
	}

	if b.needDockerHubCreds {
		term.Debugf("Docker Hub credentials are needed for image pulls")
		dockerHubUser, dockerHubPass, err := dockerhub.GetDockerHubCredentials(ctx)
		if err != nil {
			term.Debugf("Could not retrieve Docker Hub credentials: %v", err)
			term.Warnf("Docker Hub credentials are required to avoid pull throttling. Please run `docker login` or set the DOCKERHUB_USERNAME and DOCKERHUB_TOKEN environment variables. Without valid credentials, image pulls may be rate-limited or fail.")
		} else {
			term.Debugf("Using Docker Hub credentials with user %v", dockerHubUser)
			cdCmd.dockerHubUsername = dockerHubUser
			cdCmd.dockerHubAccessToken = dockerHubPass
		}
	}

	cdBuildId, err := b.runCdCommand(ctx, cdCmd)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}
	b.cdEtag = etag
	b.cdStart = time.Now()
	b.cdBuildId = cdBuildId

	for _, si := range serviceInfos {
		if si.UseAcmeCert {
			term.Infof("To activate TLS certificate for %v, run 'defang cert gen'", si.Domainname)
		}
	}

	return &client.DeployResponse{
		CdType: defangv1.CdType_CD_TYPE_AWS_CODEBUILD_BUILDID,
		CdId:   *cdBuildId,
		DeployResponse: &defangv1.DeployResponse{
			Services: serviceInfos, // TODO: Should we use the retrieved services instead?
			Etag:     etag,
		},
	}, nil
}

func (b *ByocAws) putDockerHubSecret(ctx context.Context, projectName string, username, accessToken string) (string, error) {
	type auth struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	cred := auth{Username: username, Password: accessToken}
	secretKey := b.getSecretID(projectName, "CI_REGISTRY_AUTH")
	credBytes, err := json.Marshal(cred)
	if err != nil {
		return "", err
	}

	cfg, err := b.driver.LoadConfig(ctx)
	if err != nil {
		return "", AnnotateAwsError(err)
	}

	secretsmanagerClient := secretsmanager.NewFromConfig(cfg)

	arn, err := aws.PutSecretManagerSecret(ctx, secretKey, string(credBytes), secretsmanagerClient)
	if err != nil {
		return "", err
	}
	return arn, nil
}

func (b *ByocAws) FixupServices(ctx context.Context, project *composeTypes.Project) error {
	// HACK: Use ServiceFixupper interface callback used in fixup.go to check if Docker Hub credentials are needed
	return b.checkRequiresDockerHubToken(ctx, project)
}

func (b *ByocAws) checkRequiresDockerHubToken(ctx context.Context, project *composeTypes.Project) error {
	images, err := compose.FindAllBaseImages(project)
	if err != nil {
		return err
	}

	var missingDockerhubImages []string
	for _, image := range images {
		if !dockerhub.IsDockerHubImage(image) {
			continue
		}
		parsed, err := dockerhub.ParseImage(image)
		if err != nil {
			return err
		}
		repo := parsed.Repo
		//If a image does not have a repo, it is assumed to be in the official "library" repo
		if !strings.Contains(repo, "/") {
			repo = "library/" + repo
		}
		ecrRepo := "docker/" + repo
		tag := parsed.Tag
		if tag == "" {
			tag = parsed.Digest
		}
		if tag == "" {
			tag = "latest"
		}

		found, err := b.driver.CheckImageExistOnPublicECR(ctx, ecrRepo, tag)
		if err != nil {
			term.Debugf("Error checking image %q on Public ECR: %v, assuming credentials needed", image, err)
			found = false
		}
		if !found {
			// TODO: Make provider stateless: This is a hack to get around the fact that we have lost
			// access to the service build context by the time we reach deploy as it has been uploaded
			// to S3. The last place we have access to the build context is during fixup, since only
			// AWS BYOC requires this info, we use a state variable to be set during fixup to indicate
			// that Docker Hub creds are needed, since our provider is already stateful.
			missingDockerhubImages = append(missingDockerhubImages, image)
		}
	}
	if len(missingDockerhubImages) > 0 {
		b.needDockerHubCreds = true
		term.Debugf("Docker Hub images not found on Public ECR: %v", missingDockerhubImages)
		track.Evt("NeedsDockerHubCreds", track.P("images", strings.Join(missingDockerhubImages, ",")))
	}
	return nil
}

func (b *ByocAws) findZone(ctx context.Context, domain, roleARN string) (string, error) {
	cfg, err := b.driver.LoadConfig(ctx)
	if err != nil {
		return "", AnnotateAwsError(err)
	}

	if roleARN != "" {
		stsClient := aws.NewStsFromConfig(cfg)
		creds := stscreds.NewAssumeRoleProvider(stsClient, roleARN)
		cfg.Credentials = awssdk.NewCredentialsCache(creds)
	}

	r53Client := route53.NewFromConfig(cfg)

	domain = dns.Normalize(domain)
	for {
		zones, err := aws.GetHostedZonesByName(ctx, domain, r53Client)
		if errors.Is(err, aws.ErrZoneNotFound) {
			if strings.Count(domain, ".") <= 1 {
				return "", nil
			}
			domain = domain[strings.Index(domain, ".")+1:]
			continue
		} else if err != nil {
			return "", err
		}
		if len(zones) > 1 {
			term.Warnf("Multiple hosted zones found for domain %q, using the first one: %v", domain, zones[0].Id)
		}
		return *zones[0].Id, nil
	}
}

func (b *ByocAws) PrepareDomainDelegation(ctx context.Context, req client.PrepareDomainDelegationRequest) (*client.PrepareDomainDelegationResponse, error) {
	if req.DelegateDomain == "" {
		return nil, nil // no delegate domain: services get CloudFront's own https hostname
	}
	cfg, err := b.driver.LoadConfig(ctx)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}
	r53Client := route53.NewFromConfig(cfg)

	projectDomain := req.DelegateDomain
	resolverAt := func(nsServer string) dns.Resolver {
		return dns.FabricResolver{Client: b.fabricClient, NSServer: nsServer}
	}
	nsServers, delegationSetId, err := prepareDomainDelegation(ctx, projectDomain, req.Project, b.PulumiStack, r53Client, resolverAt)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}
	resp := client.PrepareDomainDelegationResponse{
		NameServers:     nsServers,
		DelegationSetId: delegationSetId,
	}
	return &resp, nil
}

func (b *ByocAws) AccountInfo(ctx context.Context) (*client.AccountInfo, error) {
	// Use STS to get the account ID
	cfg, err := b.driver.LoadConfig(ctx)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}

	stsClient := aws.NewStsFromConfig(cfg)
	identity, err := stsClient.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return nil, AnnotateAwsError(err)
	}

	return &client.AccountInfo{
		Region:    cfg.Region,
		AccountID: *identity.Account,
		Details:   *identity.Arn, // contains the user role
		Provider:  client.ProviderAWS,
	}, nil
}

func (b *ByocAws) GetService(ctx context.Context, s *defangv1.GetRequest) (*defangv1.ServiceInfo, error) {
	all, err := b.GetServices(ctx, &defangv1.GetServicesRequest{Project: s.Project})
	if err != nil {
		return nil, err
	}
	for _, service := range all.Services {
		if service.Service.Name == s.Name {
			return service, nil
		}
	}
	return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("service %q not found", s.Name))
}

func (b *ByocAws) bucketName() string {
	return pkg.Getenv("DEFANG_CD_BUCKET", b.driver.BucketName)
}

func (b *ByocAws) environment(projectName string) (map[string]string, error) {
	region := b.driver.Region // TODO: this should be the destination region, not the CD region; make customizable

	// From https://www.pulumi.com/docs/iac/concepts/state-and-backends/#aws-s3
	defangStateUrl := fmt.Sprintf(`s3://%s?region=%s&awssdk=v2`, b.bucketName(), region)
	pulumiBackendKey, pulumiBackendValue, err := byoc.GetPulumiBackend(defangStateUrl)
	if err != nil {
		return nil, err
	}

	env := map[string]string{
		// "AWS_REGION":               region.String(), should be set by ECS (because of CD task role)
		"DEFANG_DEBUG":               os.Getenv("DEFANG_DEBUG"), // TODO: use the global DoDebug flag
		"DEFANG_JSON":                os.Getenv("DEFANG_JSON"),
		"DEFANG_ORG":                 string(b.TenantLabel), // Keep this as DEFANG_ORG for backward compatibility CD depends on this variable name
		"DEFANG_PREFIX":              b.Prefix,
		"DEFANG_PULUMI_DEBUG":        os.Getenv("DEFANG_PULUMI_DEBUG"),
		"DEFANG_PULUMI_DIFF":         os.Getenv("DEFANG_PULUMI_DIFF"),
		"DEFANG_STATE_URL":           defangStateUrl,
		"NODE_NO_WARNINGS":           "1",
		"NPM_CONFIG_UPDATE_NOTIFIER": "false",
		"PRIVATE_DOMAIN":             b.GetPrivateDomain(projectName),
		"PROJECT":                    projectName,        // may be empty
		pulumiBackendKey:             pulumiBackendValue, // TODO: make secret
		"PULUMI_AUTOMATION_API_SKIP_VERSION_CHECK":      "true",
		"PULUMI_CONFIG_PASSPHRASE":                      byoc.PulumiConfigPassphrase, // TODO: make secret
		"PULUMI_COPILOT":                                "false",
		"PULUMI_DIY_BACKEND_DISABLE_CHECKPOINT_BACKUPS": "true", // versioned bucket is used
		"PULUMI_SKIP_UPDATE_CHECK":                      "true",
		"STACK":                                         b.PulumiStack,
	}

	if targets := os.Getenv("DEFANG_PULUMI_TARGETS"); targets != "" {
		env["DEFANG_PULUMI_TARGETS"] = targets
	}

	if !term.StdoutCanColor() {
		env["NO_COLOR"] = "1"
	}

	return env, nil
}

type cdCommand struct {
	command         []string
	delegateDomain  string
	delegationSetId string
	etag            types.ETag
	mode            defangv1.DeploymentMode
	project         string

	dockerHubUsername    string
	dockerHubAccessToken string

	statesUrl string
	eventsUrl string
	ttl       string
}

func (b *ByocAws) runCdCommand(ctx context.Context, cmd cdCommand) (awscodebuild.BuildID, error) {
	// Setup the deployment environment
	env, err := b.environment(cmd.project)
	if err != nil {
		return nil, err
	}

	// APN attribution is set by Fabric via CanIUse; allow a local env override for ISVs.
	if awsApnId := pkg.Getenv("DEFANG_AWS_APN_ID", b.CanIUseConfig.AwsApnId); awsApnId != "" {
		env["DEFANG_AWS_APN_ID"] = awsApnId
	}
	if cmd.delegationSetId != "" {
		env["DELEGATION_SET_ID"] = cmd.delegationSetId
	}
	if cmd.delegateDomain != "" {
		env["DOMAIN"] = cmd.delegateDomain
	} else {
		env["DOMAIN"] = "dummy.domain"
	}
	if cmd.etag != "" {
		env["DEFANG_ETAG"] = cmd.etag
	}

	env["DEFANG_MODE"] = strings.ToLower(cmd.mode.String())
	if cmd.dockerHubUsername != "" && cmd.dockerHubAccessToken != "" {
		arn, err := b.putDockerHubSecret(ctx, cmd.project, cmd.dockerHubUsername, cmd.dockerHubAccessToken)
		if err != nil {
			term.Warnf("Could not store Docker Hub credentials in Secrets Manager, images from dockerhub may be throttled during build: %v", err)
		} else {
			env["CI_REGISTRY_CREDENTIALS_ARN"] = arn
			term.Debugf("Stored Docker Hub credentials in Secrets Manager: %s", arn)
		}
	}

	if cmd.statesUrl != "" {
		env["DEFANG_STATES_UPLOAD_URL"] = cmd.statesUrl
	}

	if cmd.eventsUrl != "" {
		env["DEFANG_EVENTS_UPLOAD_URL"] = cmd.eventsUrl
	}

	if cmd.ttl != "" {
		env["DEFANG_TTL"] = cmd.ttl
	}

	if os.Getenv("DEFANG_PULUMI_DIR") != "" {
		// Convert the environment to a human-readable array of KEY=VALUE strings for debugging
		debugEnv := []string{"AWS_REGION=" + string(b.driver.Region)}
		if awsProfile := os.Getenv("AWS_PROFILE"); awsProfile != "" {
			debugEnv = append(debugEnv, "AWS_PROFILE="+awsProfile)
		}
		for k, v := range env {
			debugEnv = append(debugEnv, k+"="+v)
		}
		if err := byoc.DebugPulumiNodeJS(ctx, debugEnv, cmd.command...); err != nil {
			return nil, err
		}
	}

	// Prepend the entrypoint; CodeBuild runs buildspec commands in a shell, not via Docker ENTRYPOINT
	args := append(cdEntrypoint(b.CDImage), cmd.command...)
	return b.driver.Run(ctx, "/app", b.CDImage, env, args...)
}

func (b *ByocAws) GetProjectUpdate(ctx context.Context, projectName string) (*defangv1.ProjectUpdate, error) {
	if projectName == "" {
		return nil, client.ErrNotExist
	}
	bucketName := b.bucketName()
	if bucketName == "" {
		if err := b.driver.FillOutputs(ctx); err != nil {
			// FillOutputs might fail if the stack is not created yet; return ErrNotExist (no bucket = no services yet)
			var cfnErr *cfn.ErrStackNotFoundException
			if errors.As(err, &cfnErr) {
				term.Debugf("FillOutputs: %v", err)
				return nil, client.ErrNotExist // no bucket = no services yet
			}
			return nil, AnnotateAwsError(err)
		}
		bucketName = b.bucketName()
	}

	cfg, err := b.driver.LoadConfig(ctx)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}

	s3Client := aws.NewS3FromConfig(cfg)
	path := b.GetProjectUpdatePath(projectName)

	term.Debug("Getting services from bucket:", bucketName, path)
	getObjectOutput, err := s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: &bucketName,
		Key:    &path,
	})
	if err != nil {
		if aws.IsS3NoSuchKeyError(err) {
			term.Debug("s3.GetObject:", err)
			return nil, client.ErrNotExist // no services yet
		}
		return nil, AnnotateAwsError(err)
	}
	defer getObjectOutput.Body.Close()
	pbBytes, err := io.ReadAll(getObjectOutput.Body)
	if err != nil {
		return nil, err
	}

	var projUpdate defangv1.ProjectUpdate
	if err := proto.Unmarshal(pbBytes, &projUpdate); err != nil {
		return nil, err
	}

	return &projUpdate, nil
}

func (b *ByocAws) GetServices(ctx context.Context, req *defangv1.GetServicesRequest) (*defangv1.GetServicesResponse, error) {
	projUpdate, err := b.GetProjectUpdate(ctx, req.Project)
	if err != nil {
		if errors.Is(err, client.ErrNotExist) {
			return &defangv1.GetServicesResponse{}, nil
		}
		return nil, err
	}

	return &defangv1.GetServicesResponse{
		Services: projUpdate.Services,
		Project:  projUpdate.Project,
	}, nil
}

func (b *ByocAws) getSecretID(projectName, name string) string {
	return b.StackDir(projectName, name) // same as defang_service.ts
}

func (b *ByocAws) PutConfig(ctx context.Context, secret *defangv1.PutConfigRequest) error {
	fqn := b.getSecretID(secret.Project, secret.Name)
	term.Debugf("Putting parameter %q", fqn)
	err := b.driver.PutSecret(ctx, fqn, secret.Value)
	return AnnotateAwsError(err)
}

func (b *ByocAws) ListConfig(ctx context.Context, req *defangv1.ListConfigsRequest) (*defangv1.Secrets, error) {
	prefix := b.getSecretID(req.Project, "")
	term.Debugf("Listing parameters with prefix %q", prefix)
	awsSecrets, err := b.driver.ListSecretsByPrefix(ctx, prefix)
	if err != nil {
		return nil, err
	}
	configs := make([]string, len(awsSecrets))
	for i, secret := range awsSecrets {
		configs[i] = strings.TrimPrefix(secret, prefix)
	}
	return &defangv1.Secrets{Names: configs}, nil
}

func (b *ByocAws) CreateUploadURL(ctx context.Context, req *defangv1.UploadURLRequest) (*defangv1.UploadURLResponse, error) {
	if err := b.SetUpCD(ctx, false); err != nil {
		return nil, err
	}

	url, err := b.driver.CreateUploadURL(ctx, byoc.UploadPrefix, req.Digest)
	if err != nil {
		return nil, err
	}
	return &defangv1.UploadURLResponse{
		Url: url,
	}, nil
}

func (b *ByocAws) QueryLogs(ctx context.Context, req *defangv1.TailRequest) (iter.Seq2[*defangv1.TailResponse, error], error) {
	// FillOutputs is needed to get the CD task ARN or the LogGroup ARNs
	// if the cloud formation stack has been destroyed, we can still query
	// logs for builds and services
	if err := b.driver.FillOutputs(ctx); err != nil {
		term.Warnf("Unable to show CD logs: %v", err) // TODO: could skip this warning if the user wasn't asking for CD logs
	}

	cfg, err := b.driver.LoadConfig(ctx)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}
	cwClient := cw.NewCloudWatchLogsClient(cfg) // assume all log groups are in the same region

	parser := &logEventParser{
		etag:     req.Etag,
		services: req.Services,
	}

	// How to tail multiple tasks/services at once?
	//  * Etag matches CD task:		tail only that CD task's logs
	//  * Etag is invalid:			treat Etag as a task ID and tail only that task's logs
	//  * No Etag, no services:		tail all tasks/services
	//  * No Etag, service:			tail all tasks/services with that service name
	//  * Valid Etag, no services: 	tail all tasks/services with that Etag
	//  * Valid Etag, service:		tail that task/service
	var logSeq iter.Seq2[cw.LogEvent, error]
	if buildID := b.deriveBuildID(req.Etag); buildID != nil && logs.LogType(req.LogType) == logs.LogTypeCD {
		cdSeq, err := b.queryOrTailLogsByBuildID(ctx, cwClient, req, buildID)
		if err != nil {
			return nil, AnnotateAwsError(err)
		}
		logSeq = cw.Flatten(cdSeq)
		// No need to filter events by etag because we only show logs from the specified task ID
		parser.etag = "" // disable etag filtering
	} else {
		logSeq, err = b.queryOrTailLogs(ctx, cwClient, req)
		if err != nil {
			return nil, AnnotateAwsError(err)
		}
	}

	return func(yield func(*defangv1.TailResponse, error) bool) {
		for event, err := range logSeq {
			if err != nil {
				// Ignore ResourceNotFoundException errors which can only happen if a log stream is missing during Query
				var resourceNotFound *cwTypes.ResourceNotFoundException
				if errors.As(err, &resourceNotFound) {
					term.Debugf("Log stream not found while tailing, skipping: %v", err)
					continue
				}
				if !yield(nil, AnnotateAwsError(err)) {
					return
				}
				continue
			}
			resp := parser.parseEvent(event)
			if resp != nil {
				if !yield(resp, nil) {
					return
				}
			}
		}
	}, nil
}

func (b *ByocAws) queryOrTailLogsByBuildID(ctx context.Context, cwClient cw.LogsClient, req *defangv1.TailRequest, buildID awscodebuild.BuildID) (iter.Seq2[[]cw.LogEvent, error], error) {
	if req.Follow {
		return b.driver.TailBuildID(ctx, cwClient, buildID)
	} else {
		start := timeutils.AsTime(req.Since, time.Time{})
		end := timeutils.AsTime(req.Until, time.Time{})
		return b.driver.QueryBuildID(ctx, cwClient, buildID, start, end, req.Limit)
	}
}

// deriveBuildID returns the BuildID if the etag refers to a CD CodeBuild build, or nil otherwise.
func (b *ByocAws) deriveBuildID(reqEtag string) awscodebuild.BuildID {
	if reqEtag == "" {
		return nil
	}
	if b.cdBuildId != nil && b.cdEtag == reqEtag {
		return b.cdBuildId
	}
	if _, err := types.ParseEtag(reqEtag); err != nil {
		return awscodebuild.BuildID(&reqEtag) // legacy: assume invalid etag is a task ID
	}
	return nil
}

func (b *ByocAws) queryOrTailLogs(ctx context.Context, cwClient cw.LogsClient, req *defangv1.TailRequest) (iter.Seq2[cw.LogEvent, error], error) {
	start := timeutils.AsTime(req.Since, time.Time{})
	end := timeutils.AsTime(req.Until, time.Time{})

	var service string
	if len(req.Services) == 1 {
		service = req.Services[0]
	}
	lgis := b.getLogGroupInputs(req.Etag, req.Project, service, req.Pattern, logs.LogType(req.LogType))
	if req.Follow {
		logSeq, err := cw.QueryAndTailLogGroups(
			ctx,
			cwClient,
			start,
			end,
			lgis...,
		)
		if err != nil {
			return nil, err
		}
		return cw.Flatten(logSeq), nil
	} else {
		logSeq, err := cw.QueryLogGroups(
			ctx,
			cwClient,
			start,
			end,
			req.Limit,
			lgis...,
		)
		if err != nil {
			return nil, err
		}
		if len(req.Services) == 0 {
			albIter, err := b.fetchAndStreamAlbLogs(ctx, req.Project, start, end, req.Pattern)
			if err != nil {
				term.Debugf("Failed to fetch ALB logs: %v", err)
			} else {
				logSeq = cw.MergeLogEvents(logSeq, albIter)
				if req.Limit > 0 {
					// take the first/last n events only from the merged stream
					if start.IsZero() {
						logSeq = cw.TakeLastN(logSeq, int(req.Limit))
					} else {
						logSeq = cw.TakeFirstN(logSeq, int(req.Limit))
					}
				}
			}
		}
		return logSeq, nil
	}
}

func (b *ByocAws) makeLogGroupARN(name string) string {
	return b.driver.MakeRegionalARN("logs", "log-group:"+name)
}

func (b *ByocAws) getLogGroupInputs(etag types.ETag, projectName, service, filter string, logType logs.LogType) []cw.LogGroupInput {
	// Escape the filter pattern to avoid problems with the CloudWatch Logs pattern syntax
	// See https://docs.aws.amazon.com/AmazonCloudWatch/latest/logs/FilterAndPatternSyntax.html
	var pattern string // TODO: add etag to filter
	if filter != "" {
		pattern = strconv.Quote(filter)
	}

	var groups []cw.LogGroupInput
	// Tail CD and builds
	if logType.Has(logs.LogTypeCD) {
		if b.driver.LogGroupARN == "" {
			term.Debug("CD stack LogGroupARN is not set; skipping CD logs")
		} else {
			cdTail := cw.LogGroupInput{LogGroupARN: b.driver.LogGroupARN, LogEventFilterPattern: pattern}
			// If we know the CD task ARN, only tail the logstream for that CD task; FIXME: store the task ID in the project's ProjectUpdate in S3 and use that
			if b.cdBuildId != nil && (b.cdEtag == etag || *b.cdBuildId == etag) {
				cdTail.LogStreamNames = []string{awscodebuild.GetLogStreamForBuildID(b.cdBuildId)}
			}
			groups = append(groups, cdTail)
			term.Debug("Query CD logs", cdTail.LogGroupARN, cdTail.LogStreamNames, filter)
		}
	}
	if logType.Has(logs.LogTypeBuild) && projectName != "" {
		buildsTail := cw.LogGroupInput{LogGroupARN: b.makeLogGroupARN(b.StackDir(projectName, stackpath.LogGroupBuilds)), LogEventFilterPattern: pattern} // must match logic in ecs/common.ts; TODO: filter by etag/service
		term.Debug("Query builds logs", buildsTail.LogGroupARN, filter)
		groups = append(groups, buildsTail)
		ecsTail := cw.LogGroupInput{LogGroupARN: b.makeLogGroupARN(b.StackDir(projectName, stackpath.LogGroupECS)), LogEventFilterPattern: pattern} // must match logic in ecs/common.ts; TODO: filter by etag/service/deploymentId
		term.Debug("Query ecs events logs", ecsTail.LogGroupARN, filter)
		groups = append(groups, ecsTail)
	}
	// Tail services
	if logType.Has(logs.LogTypeRun) && projectName != "" {
		servicesTail := cw.LogGroupInput{LogGroupARN: b.makeLogGroupARN(b.StackDir(projectName, stackpath.LogGroupServices)), LogEventFilterPattern: pattern} // must match logic in ecs/common.ts
		if service != "" && etag != "" {
			servicesTail.LogStreamNamePrefix = service + "/" + service + "_" + etag
		}
		term.Debug("Query services logs", servicesTail.LogGroupARN, servicesTail.LogStreamNamePrefix, pattern)
		groups = append(groups, servicesTail)
	}
	return groups
}

func (b *ByocAws) UpdateServiceInfo(ctx context.Context, si *defangv1.ServiceInfo, projectName, delegateDomain string, service composeTypes.ServiceConfig) error {
	if service.DomainName == "" {
		return nil
	}
	dnsRole, _ := service.Extensions["x-defang-dns-role"].(string)
	zoneId, err := b.findZone(ctx, service.DomainName, dnsRole)
	if err != nil {
		return err
	}
	if zoneId == "" {
		si.UseAcmeCert = true
		// TODO: We should add link to documentation on how the acme cert workflow works
		// TODO: Should we make this the default behavior or require the user to set a flag?
	} else {
		// Set the ZoneId so CD can manage any records for us
		si.ZoneId = zoneId
	}
	return nil
}

func (b *ByocAws) TearDownCD(ctx context.Context) error {
	term.Warn("Deleting the Defang CD cluster; currently existing stacks or configs will not be deleted, but they will be orphaned and they will need to be cleaned up manually")
	return b.driver.TearDown(ctx)
}

func (b *ByocAws) CdCommand(ctx context.Context, req client.CdCommandRequest) (*client.CdCommandResponse, error) {
	if err := b.SetUpCD(ctx, false); err != nil {
		return nil, err
	}
	etag := types.NewEtag()
	cmd := cdCommand{
		command:   []string{string(req.Command)},
		etag:      etag,
		project:   req.Project,
		statesUrl: req.StatesUrl,
		eventsUrl: req.EventsUrl,
	}
	cdBuildId, err := b.runCdCommand(ctx, cmd)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}
	b.cdEtag = etag
	b.cdStart = time.Now()
	b.cdBuildId = cdBuildId
	return &client.CdCommandResponse{ETag: etag, CdType: defangv1.CdType_CD_TYPE_AWS_CODEBUILD_BUILDID, CdId: *cdBuildId}, nil
}

func (b *ByocAws) DeleteConfig(ctx context.Context, secrets *defangv1.Secrets) error {
	ids := make([]string, len(secrets.Names))
	for i, name := range secrets.Names {
		ids[i] = b.getSecretID(secrets.Project, name)
	}
	term.Debug("Deleting parameters", ids)
	if err := b.driver.DeleteSecrets(ctx, ids...); err != nil {
		if cerr := new(aws.ErrParameterNotFound); errors.As(err, &cerr) && cerr.Message != nil {
			// All existing parameters were deleted; report the missing ones by their config name
			var missing []string
			for _, id := range strings.Split(*cerr.Message, ", ") {
				if i := slices.Index(ids, id); i >= 0 {
					missing = append(missing, secrets.Names[i])
				}
			}
			if len(missing) > 0 {
				return byoc.ErrConfigNotFound(missing)
			}
		}
		return AnnotateAwsError(err)
	}
	return nil
}

func (b *ByocAws) CdList(ctx context.Context, allRegions bool) (iter.Seq[state.Info], error) {
	if allRegions {
		cfg, err := b.driver.LoadConfig(ctx)
		if err != nil {
			return nil, AnnotateAwsError(err)
		}
		s3Client := s3.NewFromConfig(cfg)
		return b.listPulumiStacksAllRegions(ctx, s3Client)
	} else {
		bucketName := b.bucketName()
		if bucketName == "" {
			if err := b.driver.FillOutputs(ctx); err != nil {
				return nil, AnnotateAwsError(err)
			}
			bucketName = b.bucketName()
		}
		return b.listPulumiStacksInBucket(ctx, b.driver.Region, bucketName)
	}
}

func (b *ByocAws) Subscribe(ctx context.Context, req *defangv1.SubscribeRequest) (iter.Seq2[*defangv1.SubscribeResponse, error], error) {
	if err := b.driver.FillOutputs(ctx); err != nil {
		term.Warnf("Unable to get log group ARNs: %v", err)
	}

	cfg, err := b.driver.LoadConfig(ctx)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}
	cwClient := cw.NewCloudWatchLogsClient(cfg)

	lgis := b.getSubscribeLogGroupInputs(req.Project)
	logSeq, err := cw.QueryAndTailLogGroups(ctx, cwClient, b.cdStart, time.Time{}, lgis...)
	if err != nil {
		return nil, AnnotateAwsError(err)
	}

	etag, _ := types.ParseEtag(req.Etag)
	return parseSubscribeEvents(logSeq, etag, req.Services), nil
}

func (b *ByocAws) getSubscribeLogGroupInputs(projectName string) []cw.LogGroupInput {
	var groups []cw.LogGroupInput
	buildsARN := b.makeLogGroupARN(b.StackDir(projectName, stackpath.LogGroupBuilds))
	groups = append(groups, cw.LogGroupInput{LogGroupARN: buildsARN})
	ecsARN := b.makeLogGroupARN(b.StackDir(projectName, stackpath.LogGroupECS))
	groups = append(groups, cw.LogGroupInput{LogGroupARN: ecsARN})
	return groups
}

func (b *ByocAws) GetPrivateDomain(projectName string) string {
	return b.GetProjectLabel(projectName) + ".internal"
}
