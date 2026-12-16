package bundle

import (
	"fmt"

	manifestpkg "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/manifest"

	yaml "go.yaml.in/yaml/v3"
)

// constructorDoc is the OCM component constructor. It carries exactly the two
// resources the Schema Release Importer profile requires: the manifest via
// File/v1 and the release content via Dir/v1. The version is the literal
// ${VERSION}, resolved by ocm at `add component-version` time.
type constructorDoc struct {
	Components []constructorComponent `yaml:"components"`
}

type constructorComponent struct {
	Name      string                `yaml:"name"`
	Version   string                `yaml:"version"`
	Provider  constructorProvider   `yaml:"provider"`
	Resources []constructorResource `yaml:"resources"`
}

type constructorProvider struct {
	Name string `yaml:"name"`
}

type constructorResource struct {
	Name  string           `yaml:"name"`
	Type  string           `yaml:"type"`
	Input constructorInput `yaml:"input"`
}

// constructorInput is a File/v1 or Dir/v1 input. The Dir/v1 fields are pointers
// so File/v1 omits them.
type constructorInput struct {
	Type         string `yaml:"type"`
	Path         string `yaml:"path"`
	MediaType    string `yaml:"mediaType"`
	Compress     *bool  `yaml:"compress,omitempty"`
	Reproducible *bool  `yaml:"reproducible,omitempty"`
	PreserveDir  *bool  `yaml:"preserveDir,omitempty"`
}

// constructorYAML renders the component-constructor.yaml. The content input uses
// compress:false, reproducible:true, preserveDir:false, exactly as the SDD
// publication constructor and OCM profile require.
func constructorYAML(opts Options) ([]byte, error) {
	no, yes := false, true
	doc := constructorDoc{
		Components: []constructorComponent{{
			Name:     opts.Component,
			Version:  "${VERSION}",
			Provider: constructorProvider{Name: opts.Provider},
			Resources: []constructorResource{
				{
					Name: "schema-release-manifest",
					Type: "blob",
					Input: constructorInput{
						Type:      "File/v1",
						Path:      "./" + manifestFileName,
						MediaType: manifestpkg.MediaType,
					},
				},
				{
					Name: "schema-release-content",
					Type: "directoryTree",
					Input: constructorInput{
						Type:         "Dir/v1",
						Path:         "./" + contentDirName,
						MediaType:    "application/x-tar",
						Compress:     &no,
						Reproducible: &yes,
						PreserveDir:  &no,
					},
				},
			},
		}},
	}
	b, err := yaml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("marshal constructor: %w", err)
	}
	return b, nil
}
