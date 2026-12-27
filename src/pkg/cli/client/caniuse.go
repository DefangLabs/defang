package client

import (
	"cmp"
	"context"
	"errors"
	"os"

	"github.com/DefangLabs/defang/src/pkg/term"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

// CliVersion is the CLI version, set by SetupCommands from the main package's ldflags-injected value.
var CliVersion string

func CanIUseProvider(ctx context.Context, client FabricClient, provider Provider, projectName string, serviceCount int, allowUpgrade bool) error {
	info, err := provider.AccountInfo(ctx)
	if err != nil {
		return err
	}

	cdOverride := os.Getenv("DEFANG_CD_IMAGE")
	pulumiOverride := os.Getenv("DEFANG_PULUMI_VERSION")

	// Look up the previously deployed versions: the CD version is sent to fabric and used for client-side
	// pinning; the Pulumi version is reused as is.
	var preferCdVersion, prevPulumiVersion string
	if projectName != "" && !allowUpgrade && (cdOverride == "" || pulumiOverride == "") {
		if prevUpdate, err := provider.GetProjectUpdate(ctx, projectName); err != nil {
			if !errors.Is(err, ErrNotExist) {
				return err
			}
			// New project, no previous versions to pin to
		} else {
			preferCdVersion = prevUpdate.CdVersion
			prevPulumiVersion = prevUpdate.PulumiVersion
		}
	}

	resp, err := client.CanIUse(ctx, &defangv1.CanIUseRequest{
		CliVersion:        CliVersion,
		Project:           projectName,
		Provider:          info.Provider.Value(),
		ProviderAccountId: info.AccountID,
		Region:            info.Region,
		ServiceCount:      int32(serviceCount), // #nosec G115 - service count will not overflow int32
		Stack:             provider.GetStackName(),
		PreferCdVersion:   preferCdVersion,
		Driver:            provider.Driver(),
	})
	if err != nil {
		return err
	}

	// The previously deployed CD image may be unusable by the provider (e.g. it predates
	// CodeBuild); if so, use the translated image, which is forced regardless of version.
	if m, ok := provider.(cdImageMigrator); ok && preferCdVersion != "" {
		if image, ok := m.MigrateCDImage(preferCdVersion); ok {
			resp.CdImage = image
			resp.ForcedVersion = true
			resp.ForcedReason = "the previously deployed CD image is incompatible with AWS CodeBuild"
		}
	}

	forcedReason := resp.ForcedReason
	if resp.ForcedVersion && forcedReason == "" {
		forcedReason = "the previous CD image is incompatible with your CLI"
	}

	// Resolve the CD image: env override > client-side pinning > fabric response
	resp.CdImage = resolveVersion(cdOverride, resp.CdImage, preferCdVersion, "CD image", allowUpgrade, forcedReason)
	if resp.CdImage == "" {
		return errors.New("no CD image to deploy with: there is no Defang backend to look up the latest one; set DEFANG_CD_IMAGE")
	}
	// The Pulumi version is baked into the CD image and can't be customized: env override > previously
	// deployed version. Fabric's value is ignored.
	resp.PulumiVersion = cmp.Or(pulumiOverride, prevPulumiVersion)

	provider.SetCanIUseConfig(resp)
	return nil
}

// cdImageMigrator is implemented by providers that can translate a previously
// deployed CD image into one that works with the current CLI/provider.
type cdImageMigrator interface {
	MigrateCDImage(previous string) (string, bool)
}

type versionLabel string

// resolveVersion picks the version to use: env override > force upgrade > allow upgrade > pin to previous > latest.
func resolveVersion(fromEnv, fromFabric, previous string, label versionLabel, allowUpgrade bool, forcedReason string) string {
	if fromEnv != "" {
		term.Debugf("Using %s from env: %s", label, fromEnv)
		return fromEnv
	}
	if previous == "" || fromFabric == previous {
		term.Debugf("Using %s: %s", label, fromFabric)
		return fromFabric
	}
	if forcedReason != "" {
		term.Debugf("Using %s from fabric: %s", label, fromFabric)
		term.Warnf("Overriding %s: %s", label, forcedReason)
		return fromFabric
	}
	if allowUpgrade {
		term.Debugf("Using latest %s: %s", label, fromFabric)
		term.Infof("Upgrading %s to latest", label)
		return fromFabric
	}
	term.Debugf("Using previous %s: %s", label, previous)
	term.Warnf("A newer %s is available; using previously deployed version. To upgrade, re-run with --allow-upgrade or set DEFANG_ALLOW_UPGRADE=1", label)
	return previous
}
