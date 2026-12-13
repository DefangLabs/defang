package compose

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/term"
	composeTypes "github.com/compose-spec/compose-go/v2/types"
)

type FixupTarget string

const (
	BuildArgs       FixupTarget = "build argument"
	EnvironmentVars FixupTarget = "environment variable"
)

type ServiceNameReplacer struct {
	dnsResolver           client.DNSResolver
	skipPublicReplacement bool
	publicDNSUnsupported  bool // the provider assigns public hostnames at deploy time
	projectName           string
	privateServiceNames   *regexp.Regexp
	publicServiceNames    *regexp.Regexp
}

func NewServiceNameReplacer(ctx context.Context, dnsResolver client.DNSResolver, project *composeTypes.Project) ServiceNameReplacer {
	var skipPublicReplacement bool
	var publicDNSUnsupported bool
	if err := dnsResolver.UpdateShardDomain(ctx); err != nil {
		term.Debugf("failed to update shard domain: %v", err)
		skipPublicReplacement = true
		publicDNSUnsupported = errors.Is(err, errors.ErrUnsupported)
	}
	// Create a regexp to detect private service names in environment variable and build arg values
	var privateServiceNames []string // services with private "host" ports
	var publicServiceNames []string  // services with "ingress" ports
	for _, svccfg := range project.Services {
		// HACK: we only check the ports for "host" mode and don't care about the networks; TODO: consider dependsOn / networks
		if hasHostPort(svccfg) {
			privateServiceNames = append(privateServiceNames, regexp.QuoteMeta(svccfg.Name))
		} else if len(svccfg.Ports) > 0 {
			publicServiceNames = append(publicServiceNames, regexp.QuoteMeta(svccfg.Name))
		}
	}

	return ServiceNameReplacer{
		dnsResolver:           dnsResolver,
		projectName:           project.Name,
		privateServiceNames:   makeServiceNameRegex(privateServiceNames),
		publicServiceNames:    makeServiceNameRegex(publicServiceNames),
		skipPublicReplacement: skipPublicReplacement,
		publicDNSUnsupported:  publicDNSUnsupported,
	}
}

func (s *ServiceNameReplacer) replaceServiceNameWithDNS(value string, fixupTarget FixupTarget) string {
	// First check for private services
	if s.privateServiceNames != nil {
		match := s.privateServiceNames.FindStringSubmatchIndex(value)
		if match != nil {
			// [0] and [1] are the start and end of full match, resp. [2] and [3] are the start and end of the first submatch, etc.
			serviceStart := match[2]
			serviceEnd := match[3]
			serviceName := value[serviceStart:serviceEnd]
			return value[:serviceStart] + s.dnsResolver.ServicePrivateDNS(NormalizeServiceName(serviceName)) + value[serviceEnd:]
		}
	}

	// Then check for public services
	if s.publicServiceNames != nil {
		match := s.publicServiceNames.FindStringSubmatchIndex(value)
		if match != nil {
			serviceStart := match[2]
			serviceEnd := match[3]
			serviceName := value[serviceStart:serviceEnd]
			if s.skipPublicReplacement {
				// The warning names the referenced service only: the value can hold credentials.
				switch {
				case s.publicDNSUnsupported && fixupTarget == BuildArgs:
					term.Warnf("service %q: a build argument references this public service, whose hostname the cloud provider only assigns when it is deployed; the build argument is left unchanged and will not resolve to it", serviceName)
				case s.publicDNSUnsupported:
					term.Warnf("service %q: the %s references this public service, whose hostname the cloud provider assigns when it is deployed; the value is left unchanged", serviceName, fixupTarget)
				default:
					term.Warnf("service %q: reference to this public service cannot be replaced because no stack is loaded; select one with --stack and try again", serviceName)
				}
			} else {
				return value[:serviceStart] + s.dnsResolver.ServicePublicDNS(NormalizeServiceName(serviceName), s.projectName) + value[serviceEnd:]
			}
		}
	}

	return value
}

func (s *ServiceNameReplacer) ReplaceServiceNameWithDNS(serviceName string, key, value string, fixupTarget FixupTarget) string {
	val := s.replaceServiceNameWithDNS(value, fixupTarget)

	if val != value {
		term.Debugf("service %q: service name was adjusted: %s %q assigned value %q", serviceName, fixupTarget, key, val)
	} else if s.publicServiceNames != nil && s.publicServiceNames.MatchString(value) {
		term.Debugf("service %q: service name in the %s %q was not adjusted; only references to other services with port mode set to 'host' will be fixed-up", serviceName, fixupTarget, key)
	}

	return val
}

func (s *ServiceNameReplacer) ContainsPrivateServiceName(name string) bool {
	return s.privateServiceNames != nil && s.privateServiceNames.MatchString(name)
}

func isHostPort(port composeTypes.ServicePortConfig) bool {
	return port.Mode == Mode_HOST
}

func hasHostPort(service composeTypes.ServiceConfig) bool {
	return slices.ContainsFunc(service.Ports, isHostPort)
}

func makeServiceNameRegex(quotedServiceNames []string) *regexp.Regexp {
	if len(quotedServiceNames) == 0 {
		return nil
	}
	// This regexp matches service names that are not part of a longer word (e.g. "service1" but not "service1a")
	// and are followed by a slash, a colon+port, or the end of the string.
	return regexp.MustCompile(`\b(` + strings.Join(quotedServiceNames, "|") + `)(?:\/|:\d+|$)`) // first submatch is service name
}
