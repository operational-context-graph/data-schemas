package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gowebpki/jcs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	yaml "go.yaml.in/yaml/v3"

	"github.com/operational-context-graph/data-schemas/tools/internal/release"

	manifestpkg "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/manifest"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	return abs
}

func testSource() release.Source {
	return release.Source{
		Repository: "https://example.org/repo",
		Commit:     "0123456789abcdef0123456789abcdef01234567",
	}
}

func buildInto(t *testing.T, out string) Result {
	t.Helper()
	res, err := Build(Options{
		Root:           filepath.Join(repoRoot(t), "artifacts"),
		OutDir:         out,
		LedgerPath:     filepath.Join(out, "revisions.json"),
		SchemaVersion:  "0.1.0",
		Source:         testSource(),
		RegistryOrigin: "https://operational-context-graph.dev",
		FormatSchemaID: "https://operational-context-graph.dev/meta/schema-release-manifest",
	})
	require.NoError(t, err)
	return res
}

func readManifest(t *testing.T, path string) release.Manifest {
	t.Helper()
	var m release.Manifest
	require.NoError(t, json.Unmarshal(readFile(t, path), &m)) // the manifest struct uses json tags
	return m
}

// readFile reads a bundle file the test just wrote.
func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // test reads a bundle file it just wrote
	require.NoError(t, err)
	return b
}

func TestBuild_ManifestBytesAreJCS(t *testing.T) {
	out := t.TempDir()
	res := buildInto(t, out)
	got := readFile(t, res.ManifestPath)

	// The written manifest must already be in canonical JCS form: re-running JCS
	// over it is a no-op, and it carries no trailing newline.
	canonical, err := jcs.Transform(got)
	require.NoError(t, err)
	assert.Equal(t, canonical, got, "manifest file must be canonical JCS bytes")
	assert.NotEqual(t, byte('\n'), got[len(got)-1], "JCS has no trailing newline")
}

func TestBuild_EveryBundlePathResolvesToOneFile(t *testing.T) {
	out := t.TempDir()
	res := buildInto(t, out)
	m := readManifest(t, res.ManifestPath)
	contentDir := res.ContentDir

	// Collect every descriptor's bundlePath + expected digest/size.
	type want struct {
		digest string
		size   int64
	}
	wants := map[string]want{}
	for _, a := range m.Artifacts {
		wants[a.Payload.BundlePath] = want{a.Payload.Digest, a.Payload.Size}
		for _, r := range a.Resources {
			wants[r.BundlePath] = want{r.Digest, r.Size}
		}
	}
	require.NotEmpty(t, wants)

	// Each bundlePath resolves to exactly one regular file with matching bytes.
	for bp, w := range wants {
		p := filepath.Join(contentDir, filepath.FromSlash(bp))
		info, err := os.Lstat(p)
		require.NoError(t, err, "bundlePath %q must exist", bp)
		require.True(t, info.Mode().IsRegular(), "%q must be a regular file", bp)
		assert.Equal(t, os.FileMode(fileMode), info.Mode().Perm(), "%q mode", bp)

		b := readFile(t, p)
		sum := sha256.Sum256(b)
		assert.Equal(t, "sha-256:"+hex.EncodeToString(sum[:]), w.digest, "%q digest", bp)
		assert.Equal(t, w.size, int64(len(b)), "%q size", bp)
	}

	// No file under release-content is unreferenced by a bundlePath.
	var onDisk []string
	err := filepath.Walk(contentDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			rel, err := filepath.Rel(contentDir, p)
			require.NoError(t, err)
			onDisk = append(onDisk, filepath.ToSlash(rel))
		}
		return nil
	})
	require.NoError(t, err)
	assert.Len(t, onDisk, len(wants), "release-content must hold exactly the bundlePath files")
	for _, p := range onDisk {
		_, ok := wants[p]
		assert.True(t, ok, "file %q on disk has no bundlePath", p)
	}
}

func TestBuild_ConstructorProfile(t *testing.T) {
	out := t.TempDir()
	res := buildInto(t, out)

	b := readFile(t, res.ConstructorPath)
	var doc constructorDoc
	require.NoError(t, yaml.Unmarshal(b, &doc))

	require.Len(t, doc.Components, 1, "exactly one component version")
	c := doc.Components[0]
	assert.Equal(t, "${VERSION}", c.Version, "version is the literal resolved by ocm")
	assert.NotEmpty(t, c.Name)
	assert.NotEmpty(t, c.Provider.Name)
	require.Len(t, c.Resources, 2, "exactly the two profile resources")

	manifestRes := c.Resources[0]
	assert.Equal(t, "schema-release-manifest", manifestRes.Name)
	assert.Equal(t, "blob", manifestRes.Type)
	assert.Equal(t, "File/v1", manifestRes.Input.Type)
	assert.Equal(t, manifestpkg.MediaType, manifestRes.Input.MediaType)
	assert.Nil(t, manifestRes.Input.Compress, "File/v1 has no compress field")

	contentRes := c.Resources[1]
	assert.Equal(t, "schema-release-content", contentRes.Name)
	assert.Equal(t, "directoryTree", contentRes.Type)
	assert.Equal(t, "Dir/v1", contentRes.Input.Type)
	assert.Equal(t, "application/x-tar", contentRes.Input.MediaType)
	require.NotNil(t, contentRes.Input.Compress)
	require.NotNil(t, contentRes.Input.Reproducible)
	require.NotNil(t, contentRes.Input.PreserveDir)
	assert.False(t, *contentRes.Input.Compress, "compress must be false")
	assert.True(t, *contentRes.Input.Reproducible, "reproducible must be true")
	assert.False(t, *contentRes.Input.PreserveDir, "preserveDir must be false")

	// No extraIdentity, component references, or OCM sources are emitted
	// (profile rules). Check for the YAML keys at the start of a trimmed line so
	// "resources:" does not match "sources:".
	for _, line := range strings.Split(string(b), "\n") {
		trimmed := strings.TrimSpace(line)
		assert.NotEqual(t, "extraIdentity:", trimmed)
		assert.NotEqual(t, "references:", trimmed)
		assert.NotEqual(t, "sources:", trimmed)
	}
}

func TestBuild_Deterministic(t *testing.T) {
	// Determinism of the derived bytes: a shared ledger keeps each artifact's
	// revision stable across two runs, so the content tree and constructor are
	// byte-identical. The second run advances the schemaVersion (0.1.0 -> 0.2.0);
	// a same-version second run would be a re-publish, which the schemaVersion-
	// advance rule rejects. The manifest bytes themselves differ only by
	// previousRelease and schemaVersion, so determinism is asserted over the
	// content tree and the stable revisions, checked in
	// TestBuild_CarriesRevisionsForwardAcrossReleases.
	ledgerPath := filepath.Join(t.TempDir(), "revisions.json")
	build := func(version string) Result {
		res, err := Build(Options{
			Root:           filepath.Join(repoRoot(t), "artifacts"),
			OutDir:         t.TempDir(),
			LedgerPath:     ledgerPath,
			SchemaVersion:  version,
			Source:         testSource(),
			RegistryOrigin: "https://operational-context-graph.dev",
			FormatSchemaID: "https://operational-context-graph.dev/meta/schema-release-manifest",
		})
		require.NoError(t, err)
		return res
	}
	a := build("0.1.0") // first run mints revisions and writes the ledger
	b := build("0.2.0") // second run reuses the revisions (bytes unchanged)

	// The constructor is independent of release history, so it is byte-identical.
	ac := readFile(t, a.ConstructorPath)
	bc := readFile(t, b.ConstructorPath)
	assert.Equal(t, ac, bc, "constructor must be byte-identical")

	// Content files byte-identical: the stable revisions bind identical bound
	// descriptors, and the other payloads do not depend on release history.
	require.Equal(t, a.Files, b.Files)
	for _, bp := range a.Files {
		af := readFile(t, filepath.Join(a.ContentDir, filepath.FromSlash(bp)))
		bf := readFile(t, filepath.Join(b.ContentDir, filepath.FromSlash(bp)))
		assert.Equal(t, af, bf, "%s content must be byte-identical", bp)
	}
}

// TestBuild_CarriesRevisionsForwardAcrossReleases confirms a shared ledger keeps
// each artifact's revision stable when its bytes do not change, while the second
// release advances the schemaVersion and records its predecessor.
func TestBuild_CarriesRevisionsForwardAcrossReleases(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "revisions.json")
	build := func(version string) Result {
		res, err := Build(Options{
			Root:           filepath.Join(repoRoot(t), "artifacts"),
			OutDir:         t.TempDir(),
			LedgerPath:     ledgerPath,
			SchemaVersion:  version,
			Source:         testSource(),
			RegistryOrigin: "https://operational-context-graph.dev",
			FormatSchemaID: "https://operational-context-graph.dev/meta/schema-release-manifest",
		})
		require.NoError(t, err)
		return res
	}
	a := build("0.1.0") // first run mints revisions, writes the ledger
	b := build("0.2.0") // second run reuses revisions (bytes unchanged), advances

	ma := readManifest(t, a.ManifestPath)
	mb := readManifest(t, b.ManifestPath)
	assert.Nil(t, ma.PreviousRelease, "first run has no predecessor")
	require.NotNil(t, mb.PreviousRelease, "second run points at the first")
	assert.Equal(t, "0.1.0", mb.PreviousRelease.SchemaVersion)

	revA := map[string]string{}
	for _, x := range ma.Artifacts {
		revA[x.Kind+"/"+x.ArtifactType] = x.ArtifactRevision
	}
	for _, x := range mb.Artifacts {
		assert.Equal(t, revA[x.Kind+"/"+x.ArtifactType], x.ArtifactRevision,
			"%s revision stable across rebuild", x.ArtifactType)
	}
}

func TestBuild_WritesLedgerWithULIDRevisions(t *testing.T) {
	out := t.TempDir()
	res := buildInto(t, out)
	require.NotEmpty(t, res.LedgerPath)

	ledger, err := release.LoadLedger(res.LedgerPath)
	require.NoError(t, err)
	require.NotEmpty(t, ledger.Artifacts)

	m := readManifest(t, res.ManifestPath)
	ledRev := map[string]string{}
	for _, e := range ledger.Artifacts {
		ledRev[e.Kind+"/"+e.ArtifactType] = e.Revision
	}
	for _, a := range m.Artifacts {
		// Every manifest revision is a 26-char ULID that matches the ledger, and
		// is NOT the content digest.
		assert.Len(t, a.ArtifactRevision, 26, "%s revision is a ULID", a.ArtifactType)
		assert.Equal(t, ledRev[a.Kind+"/"+a.ArtifactType], a.ArtifactRevision)
		assert.NotContains(t, a.Payload.Digest, a.ArtifactRevision)
	}
}

func TestBuild_SourceMappingPayloadIsBound(t *testing.T) {
	out := t.TempDir()
	res := buildInto(t, out)
	m := readManifest(t, res.ManifestPath)

	mappings := 0
	for _, a := range m.Artifacts {
		if a.Kind != "source-mapping" {
			continue
		}
		mappings++

		// The shipped descriptor is the selector-bound form: sourceSchema and every
		// transformation targetSchema carry a revision.
		b := readFile(t, filepath.Join(res.ContentDir, filepath.FromSlash(a.Payload.BundlePath)))
		var doc struct {
			SourceSchema struct {
				Revision string `json:"revision"`
			} `json:"sourceSchema"`
			Programs struct {
				Condition *struct {
					ProgramRef    string `json:"programRef"`
					ProgramDigest string `json:"programDigest"`
				} `json:"condition"`
				Transformations []struct {
					ProgramRef    string `json:"programRef"`
					ProgramDigest string `json:"programDigest"`
					TargetSchema  struct {
						Revision string `json:"revision"`
					} `json:"targetSchema"`
				} `json:"transformations"`
			} `json:"programs"`
		}
		require.NoError(t, json.Unmarshal(b, &doc))
		assert.NotEmpty(t, doc.SourceSchema.Revision, "%s sourceSchema revision bound", a.ArtifactType)
		require.NotEmpty(t, doc.Programs.Transformations)
		for _, tr := range doc.Programs.Transformations {
			assert.NotEmpty(t, tr.TargetSchema.Revision, "%s targetSchema revision bound", a.ArtifactType)
		}

		// The bundle derives each programDigest from the shipped program bytes; the
		// author does not hand-enter it. Recompute it from the shipped program file
		// at the resource bundlePath and confirm the descriptor matches.
		digestOf := func(ref string) string {
			for _, r := range a.Resources {
				if r.Name == ref {
					pb := readFile(t, filepath.Join(res.ContentDir, filepath.FromSlash(r.BundlePath)))
					s := sha256.Sum256(pb)
					return "sha-256:" + hex.EncodeToString(s[:])
				}
			}
			t.Fatalf("%s: no resource for programRef %q", a.ArtifactType, ref)
			return ""
		}
		if doc.Programs.Condition != nil {
			assert.Equal(t, digestOf(doc.Programs.Condition.ProgramRef), doc.Programs.Condition.ProgramDigest,
				"%s condition programDigest derived from shipped bytes", a.ArtifactType)
		}
		for _, tr := range doc.Programs.Transformations {
			assert.Equal(t, digestOf(tr.ProgramRef), tr.ProgramDigest,
				"%s transformation programDigest derived from shipped bytes", a.ArtifactType)
		}

		// The manifest payload descriptor commits to those exact bound bytes.
		sum := sha256.Sum256(b)
		assert.Equal(t, "sha-256:"+hex.EncodeToString(sum[:]), a.Payload.Digest,
			"%s payload digest commits to the bound descriptor", a.ArtifactType)
		assert.Equal(t, int64(len(b)), a.Payload.Size)
	}
	require.Positive(t, mappings, "the manifest must contain source mappings")
}

func TestCheckRelPath(t *testing.T) {
	bad := []string{"", "/abs/path", "a/../b", "./a", "a//b", `a\b`, ".."}
	for _, p := range bad {
		assert.Error(t, checkRelPath(p), "want error for %q", p)
	}
	good := []string{"a", "a/b", "schema/canonical/device/schema.json"}
	for _, p := range good {
		assert.NoError(t, checkRelPath(p), "want no error for %q", p)
	}
}
