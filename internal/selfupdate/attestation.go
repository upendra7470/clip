package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

const (
	attestationsURL = "https://api.github.com/repos/upendra7470/clip/attestations/"
	releaseWorkflow = "https://github.com/upendra7470/clip/.github/workflows/release.yml@refs/tags/"
	githubIssuer    = "https://token.actions.githubusercontent.com"
	slsaProvenance  = "https://slsa.dev/provenance/v1"
)

func (source releaseSource) verifyReleaseChecksums(ctx context.Context, tag string, checksums []byte) error {
	digest := sha256.Sum256(checksums)
	data, err := source.metadata(ctx, fmt.Sprintf("%ssha256:%x", attestationsURL, digest))
	if err != nil {
		return fmt.Errorf("fetching GitHub build attestations: %w", err)
	}
	var response struct {
		Attestations []struct {
			Bundle json.RawMessage `json:"bundle"`
		} `json:"attestations"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return fmt.Errorf("reading GitHub build attestations: %w", err)
	}
	if len(response.Attestations) == 0 {
		return errors.New("GitHub returned no build attestation for checksums.txt")
	}

	trustedRoot, err := root.FetchTrustedRootWithOptions(tuf.DefaultOptions().WithContext(ctx).WithDisableLocalCache())
	if err != nil {
		return fmt.Errorf("loading Sigstore trust roots: %w", err)
	}
	verifier, err := verify.NewVerifier(trustedRoot, verify.WithTransparencyLog(1), verify.WithObserverTimestamps(1))
	if err != nil {
		return err
	}
	identity, err := verify.NewShortCertificateIdentity(githubIssuer, "", releaseWorkflow+tag, "")
	if err != nil {
		return err
	}
	policy := verify.NewPolicy(verify.WithArtifactDigest("sha256", digest[:]), verify.WithCertificateIdentity(identity))
	for _, entry := range response.Attestations {
		var signed bundle.Bundle
		if err := json.Unmarshal(entry.Bundle, &signed); err != nil {
			continue
		}
		result, err := verifier.Verify(&signed, policy)
		if err == nil && result.Statement != nil && result.Statement.PredicateType == slsaProvenance {
			return nil
		}
	}
	return errors.New("no valid Sigstore provenance from the Clip release workflow for " + tag)
}
