package client

import (
	"fmt"

	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

// CdVersion is the pulumi-defang release whose CD images this CLI deploys with when
// there is no previously deployed one (that is taken from the project's state) and
// DEFANG_CD_IMAGE is not set. Bump it, in a CLI release, to roll out a new CD.
const CdVersion = "v2.12.2"

// DefaultCdImage returns the CD image of CdVersion for the given provider, or ""
// if pulumi-defang does not publish one (DigitalOcean). The repositories and the
// "<version>-<cloud>" tags are those of pulumi-defang's release workflow.
func DefaultCdImage(provider defangv1.Provider) string {
	var repo, cloud string
	switch provider {
	case defangv1.Provider_AWS:
		repo, cloud = "public.ecr.aws/defang-io/cd", "aws"
	case defangv1.Provider_GCP:
		repo, cloud = "us-central1-docker.pkg.dev/defang-io/public/cd", "gcp"
	case defangv1.Provider_AZURE:
		repo, cloud = "defang.azurecr.io/cd", "azure"
	case defangv1.Provider_SCALEWAY:
		repo, cloud = "rg.fr-par.scw.cloud/defang/cd", "scaleway"
	default:
		return ""
	}
	return fmt.Sprintf("%s:%s-%s", repo, CdVersion, cloud)
}
