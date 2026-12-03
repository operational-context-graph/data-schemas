package release

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestValidateDescriptors_RealArtifactsPass runs the schema-artifacts descriptor
// validator against every source mapping in a manifest built from the repo's
// real artifacts. It proves the selector binding produces descriptors the parser
// accepts at release time.
func TestValidateDescriptors_RealArtifactsPass(t *testing.T) {
	m := buildManifest(t)
	root := filepath.Join(repoRoot(t), "artifacts")
	require.NoError(t, ValidateDescriptors(m, root))
}

// TestValidateDescriptors_BindsSelectors confirms every source mapping in the
// test manifest carries dependencies with bound revisions, so the validator has
// a selector to resolve. A manifest with no source mapping would make the pass
// vacuous.
func TestValidateDescriptors_BindsSelectors(t *testing.T) {
	m := buildManifest(t)
	mappings := 0
	for _, a := range m.Artifacts {
		if a.Kind == "source-mapping" {
			mappings++
			require.NotEmpty(t, a.Dependencies, "a source mapping must have schema dependencies")
			for _, d := range a.Dependencies {
				require.NotEmpty(t, d.ArtifactRevision, "dependency revision must be bound")
			}
		}
	}
	require.Positive(t, mappings, "the test manifest must contain source mappings")
}

// TestValidateDescriptors_UnresolvedSchemaRef fails when a source mapping
// references a schema id that is not among the release's schema revisions, so
// selector binding cannot resolve it. Dropping every schema artifact from the
// manifest leaves the source mappings' references unbindable.
func TestValidateDescriptors_UnresolvedSchemaRef(t *testing.T) {
	m := buildManifest(t)
	kept := m.Artifacts[:0:0]
	for _, a := range m.Artifacts {
		if a.Kind != "schema" {
			kept = append(kept, a)
		}
	}
	m.Artifacts = kept

	root := filepath.Join(repoRoot(t), "artifacts")
	err := ValidateDescriptors(m, root)
	require.Error(t, err, "a source mapping whose schema refs cannot bind must fail")
	require.Contains(t, err.Error(), "does not resolve to a schema revision")
}

// TestValidateDescriptors_MissingMappingDir fails when the manifest names a
// source mapping whose descriptor is not found under root.
func TestValidateDescriptors_MissingMappingDir(t *testing.T) {
	m := buildManifest(t)
	err := ValidateDescriptors(m, t.TempDir())
	require.Error(t, err, "a source mapping with no descriptor under root must fail")
	require.Contains(t, err.Error(), "no source mapping with id")
}
