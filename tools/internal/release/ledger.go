package release

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

// ledgerFormatVersion is the revision ledger's own format version. Only the
// major component is enforced on load.
const ledgerFormatVersion = "1.0.0"

// LedgerEntry records one logical artifact's assigned revision and the content
// digest that revision was minted for. The digest is the change detector; the
// revision is the stable opaque label.
type LedgerEntry struct {
	Kind                      string `json:"kind"`
	ArtifactType              string `json:"artifactType"`
	Revision                  string `json:"revision"`
	Digest                    string `json:"digest"`
	CreatedUnderSchemaVersion string `json:"createdUnderSchemaVersion"`
}

// Ledger is the publisher's committed record of artifact revisions
// (releases/revisions.json). It carries revisions forward across releases: an
// artifact keeps its revision until its content changes. The ledger is NOT the
// release manifest; it holds only the minimal revision bookkeeping the builder
// needs, so committing it does not commit the manifest.
//
// Each artifact is keyed on its logical identity, kind/artifactType, not on its
// digest. The digest is the change detector stored under that key: a lookup
// finds the entry by name, then compares digests to decide whether to reuse the
// stored revision or mint a new one.
//
// The Schema Registry owner requires the artifact revision to be an opaque,
// time-orderable label minted only when an artifact changes — distinct from the
// content digest. A stateless publisher cannot satisfy "same revision while
// unchanged" without prior state, so the ledger holds it.
type Ledger struct {
	FormatVersion   string           `json:"formatVersion"`
	PreviousRelease *PreviousRelease `json:"previousRelease,omitempty"`
	Artifacts       []LedgerEntry    `json:"artifacts"`

	index   map[string]int         // kind/artifactType -> position in Artifacts
	entropy func() (string, error) // ULID minter; overridable in tests
}

// LoadLedger reads the ledger at path. A missing file yields an empty ledger
// (the first release). A present-but-malformed file is an error.
func LoadLedger(path string) (*Ledger, error) {
	l := &Ledger{FormatVersion: ledgerFormatVersion}
	b, err := os.ReadFile(path) //nolint:gosec // path is the operator-supplied ledger location
	switch {
	case os.IsNotExist(err):
		l.rebuildIndex()
		return l, nil
	case err != nil:
		return nil, fmt.Errorf("read ledger %s: %w", path, err)
	}
	if err := json.Unmarshal(b, l); err != nil {
		return nil, fmt.Errorf("parse ledger %s: %w", path, err)
	}
	if l.FormatVersion == "" {
		l.FormatVersion = ledgerFormatVersion
	}
	if err := checkLedgerVersion(l.FormatVersion); err != nil {
		return nil, fmt.Errorf("ledger %s: %w", path, err)
	}
	l.rebuildIndex()
	return l, nil
}

// checkLedgerVersion rejects a ledger whose major format version this tool does
// not understand. A future ledger would be silently misread otherwise.
func checkLedgerVersion(v string) error {
	major, _, ok := strings.Cut(v, ".")
	wantMajor, _, _ := strings.Cut(ledgerFormatVersion, ".")
	if !ok || major != wantMajor {
		return fmt.Errorf("unsupported ledger formatVersion %q (this tool handles %s.x)", v, wantMajor)
	}
	return nil
}

func (l *Ledger) rebuildIndex() {
	l.index = make(map[string]int, len(l.Artifacts))
	for i, e := range l.Artifacts {
		l.index[e.Kind+"/"+e.ArtifactType] = i
	}
	if l.entropy == nil {
		l.entropy = newULID
	}
}

// Resolve returns the revision and createdUnderSchemaVersion for an artifact,
// applying the carry-forward rule and updating the ledger in place:
//   - absent: mint a new revision, createdUnder = schemaVersion.
//   - present, digest unchanged: reuse the stored revision and createdUnder.
//   - present, digest changed: mint a new revision, createdUnder = schemaVersion.
//
// changed reports whether the artifact is new or changed in this release. An
// error is returned only when minting a new revision fails.
func (l *Ledger) Resolve(kind, artifactType, digest, schemaVersion string) (revision, createdUnder string, changed bool, err error) {
	if l.index == nil || l.entropy == nil {
		l.rebuildIndex() // tolerate a directly-constructed Ledger
	}
	key := kind + "/" + artifactType
	if i, ok := l.index[key]; ok {
		e := l.Artifacts[i]
		if e.Digest == digest {
			return e.Revision, e.CreatedUnderSchemaVersion, false, nil
		}
		// Content changed: new revision, record the new digest and this release.
		var rev string
		if rev, err = l.entropy(); err != nil {
			return "", "", false, fmt.Errorf("mint revision for %s: %w", key, err)
		}
		e.Revision = rev
		e.Digest = digest
		e.CreatedUnderSchemaVersion = schemaVersion
		l.Artifacts[i] = e
		return e.Revision, e.CreatedUnderSchemaVersion, true, nil
	}
	// New artifact.
	var rev string
	if rev, err = l.entropy(); err != nil {
		return "", "", false, fmt.Errorf("mint revision for %s: %w", key, err)
	}
	e := LedgerEntry{
		Kind:                      kind,
		ArtifactType:              artifactType,
		Revision:                  rev,
		Digest:                    digest,
		CreatedUnderSchemaVersion: schemaVersion,
	}
	l.index[key] = len(l.Artifacts)
	l.Artifacts = append(l.Artifacts, e)
	return e.Revision, e.CreatedUnderSchemaVersion, true, nil
}

// Marshal serializes the ledger deterministically: entries sorted by kind then
// artifactType, two-space indent, matching the release input's formatting.
func (l *Ledger) Marshal() ([]byte, error) {
	out := Ledger{
		FormatVersion:   l.FormatVersion,
		PreviousRelease: l.PreviousRelease,
		Artifacts:       append([]LedgerEntry(nil), l.Artifacts...),
	}
	if out.FormatVersion == "" {
		out.FormatVersion = ledgerFormatVersion
	}
	sort.Slice(out.Artifacts, func(i, j int) bool {
		if out.Artifacts[i].Kind != out.Artifacts[j].Kind {
			return out.Artifacts[i].Kind < out.Artifacts[j].Kind
		}
		return out.Artifacts[i].ArtifactType < out.Artifacts[j].ArtifactType
	})
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal ledger: %w", err)
	}
	return b, nil
}

// Prior returns the predecessor release pointer to place in a new manifest's
// previousRelease, or nil for the first release.
func (l *Ledger) Prior() *PreviousRelease {
	return l.PreviousRelease
}

// RecordRelease stores this release as the predecessor for the next release,
// bound to the exact manifest bytes just built (schemaVersion + manifestDigest).
// The caller invokes it after a successful build, before persisting the ledger.
func (l *Ledger) RecordRelease(schemaVersion, manifestDigest string) {
	l.PreviousRelease = &PreviousRelease{
		SchemaVersion:  schemaVersion,
		ManifestDigest: manifestDigest,
	}
}

// monotonic entropy makes ULIDs minted within the same millisecond strictly
// increasing, preserving creation order (the time-orderable requirement).
// Guarded because ulid.MonotonicEntropy is not safe for concurrent use.
var (
	ulidMu      sync.Mutex
	ulidEntropy = ulid.Monotonic(rand.Reader, 0)
)

// newULID mints a time-ordered ULID. ULIDs are opaque and chronologically
// sortable, which is index-friendly downstream (the Schema Registry rationale). Same-
// millisecond ULIDs are strictly increasing via the monotonic entropy source.
// It returns an error instead of panicking if the monotonic entropy overflows
// within a single millisecond (ulid.ErrMonotonicOverflow).
func newULID() (string, error) {
	ulidMu.Lock()
	defer ulidMu.Unlock()
	id, err := ulid.New(ulid.Timestamp(time.Now()), ulidEntropy)
	if err != nil {
		return "", fmt.Errorf("mint ULID: %w", err)
	}
	return id.String(), nil
}

// SetMinter overrides the revision minter. It exists for deterministic tests; a
// production build uses the default ULID minter.
func (l *Ledger) SetMinter(mint func() (string, error)) {
	l.entropy = mint
}
