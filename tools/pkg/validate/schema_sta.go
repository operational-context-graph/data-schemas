package validate

import (
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// denySchemaLoader refuses every remote schema fetch. Registering it guarantees
// the compiler never reaches the network.
type denySchemaLoader struct{}

func (denySchemaLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("remote schema fetch denied: %s", url)
}

// MetaSchemaValidate validates an instance against a meta-schema document, both
// already parsed into map[string]any. It is used for descriptor and ocg-dsl
// validation against the schemas under schemas/.
func MetaSchemaValidate(metaSchema, instance any, label string) error {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(denySchemaLoader{})

	loc := "mem://meta/" + label
	if err := c.AddResource(loc, metaSchema); err != nil {
		return fmt.Errorf("add %s meta-schema: %w", label, err)
	}
	sch, err := c.Compile(loc)
	if err != nil {
		return fmt.Errorf("compile %s meta-schema: %w", label, err)
	}
	if err := sch.Validate(instance); err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	return nil
}
