package apiv1

// Minimal JSON Schema validator for the subset of OpenAPI schemas used by the
// ported contract tests: $ref, type (incl. "null" unions), properties, required,
// items, enum, const, minLength, minimum, maximum, maxItems, allOf, anyOf,
// oneOf. It exists so the ported assertions validate against the same authored
// schemas as the Python contract tests (no new runtime dependency).

import (
	"fmt"
	"math"
	"strings"
)

type schemaValidator struct {
	components map[string]any
	stack      map[string]bool
}

func newSchemaValidator(spec any) (*schemaValidator, error) {
	root, ok := spec.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("spec is not an object")
	}
	components, ok := root["components"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("spec has no components")
	}
	schemas, ok := components["schemas"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("components has no schemas")
	}
	return &schemaValidator{components: schemas, stack: map[string]bool{}}, nil
}

func (v *schemaValidator) validate(instance any, schema any) error {
	return v.validateAt(instance, schema, "$")
}

func (v *schemaValidator) validateAt(instance any, schema any, path string) error {
	if schema == nil {
		return nil
	}
	m, ok := schema.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: schema is not an object", path)
	}
	if ref, ok := m["$ref"].(string); ok {
		name := ref
		if idx := strings.LastIndex(ref, "/"); idx >= 0 {
			name = ref[idx+1:]
		}
		if v.stack[name] {
			// Cyclic reference: the referenced definition is already being
			// validated higher in the tree; nothing further to check here.
			return nil
		}
		resolved, ok := v.components[name]
		if !ok {
			return fmt.Errorf("%s: missing schema %q", path, name)
		}
		v.stack[name] = true
		defer delete(v.stack, name)
		return v.validateAt(instance, resolved, path)
	}
	if all, ok := m["allOf"].([]any); ok {
		for _, sub := range all {
			if err := v.validateAt(instance, sub, path); err != nil {
				return err
			}
		}
	}
	if anySchemas, ok := m["anyOf"].([]any); ok {
		okAny := false
		for _, sub := range anySchemas {
			if err := v.validateAt(instance, sub, path); err == nil {
				okAny = true
				break
			}
		}
		if !okAny {
			return fmt.Errorf("%s: does not match any anyOf branch", path)
		}
	}
	if oneSchemas, ok := m["oneOf"].([]any); ok {
		hits := 0
		for _, sub := range oneSchemas {
			if err := v.validateAt(instance, sub, path); err == nil {
				hits++
			}
		}
		if hits != 1 {
			return fmt.Errorf("%s: matches %d oneOf branches, want 1", path, hits)
		}
	}
	if enum, ok := m["enum"].([]any); ok {
		found := false
		for _, e := range enum {
			if jsonEqual(instance, e) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%s: %v is not one of %v", path, instance, enum)
		}
	}
	if constVal, ok := m["const"]; ok {
		if !jsonEqual(instance, constVal) {
			return fmt.Errorf("%s: %v is not %v", path, instance, constVal)
		}
	}
	if t, ok := m["type"]; ok {
		types := []string{}
		switch x := t.(type) {
		case string:
			types = append(types, x)
		case []any:
			for _, e := range x {
				if s, ok := e.(string); ok {
					types = append(types, s)
				}
			}
		}
		if !matchesType(instance, types) {
			return fmt.Errorf("%s: expected type %v, got %T (%v)", path, types, instance, instance)
		}
	}
	if s, ok := m["minLength"].(float64); ok {
		if str, ok := instance.(string); ok && len(str) < int(s) {
			return fmt.Errorf("%s: string shorter than %d", path, int(s))
		}
	}
	if n, ok := m["minimum"].(float64); ok {
		if f, ok := numericValue(instance); ok && f < n {
			return fmt.Errorf("%s: %v is less than %v", path, f, n)
		}
	}
	if n, ok := m["maximum"].(float64); ok {
		if f, ok := numericValue(instance); ok && f > n {
			return fmt.Errorf("%s: %v is greater than %v", path, f, n)
		}
	}
	if n, ok := m["maxItems"].(float64); ok {
		if arr, ok := instance.([]any); ok && len(arr) > int(n) {
			return fmt.Errorf("%s: %d items exceeds maxItems %d", path, len(arr), int(n))
		}
	}
	if props, ok := m["properties"].(map[string]any); ok {
		obj, ok := instance.(map[string]any)
		if !ok {
			return nil
		}
		for key, sub := range props {
			if val, exists := obj[key]; exists {
				if err := v.validateAt(val, sub, path+"."+key); err != nil {
					return err
				}
			}
		}
	}
	if required, ok := m["required"].([]any); ok {
		obj, ok := instance.(map[string]any)
		if !ok {
			return nil
		}
		for _, key := range required {
			k, ok := key.(string)
			if !ok {
				continue
			}
			if _, exists := obj[k]; !exists {
				return fmt.Errorf("%s: missing required key %q", path, k)
			}
		}
	}
	if items, ok := m["items"]; ok {
		arr, ok := instance.([]any)
		if !ok {
			return nil
		}
		for i, item := range arr {
			if err := v.validateAt(item, items, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func matchesType(instance any, types []string) bool {
	for _, t := range types {
		if t == "null" {
			if instance == nil {
				return true
			}
			continue
		}
		ok := false
		switch t {
		case "string":
			_, ok = instance.(string)
		case "boolean":
			_, ok = instance.(bool)
		case "object":
			_, ok = instance.(map[string]any)
		case "array":
			_, ok = instance.([]any)
		case "integer":
			_, ok = numericValue(instance)
			if ok {
				if f, isFloat := instance.(float64); isFloat && f != math.Trunc(f) {
					ok = false
				}
			}
		case "number":
			_, ok = numericValue(instance)
		}
		if ok {
			return true
		}
	}
	return false
}

func numericValue(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func jsonEqual(a, b any) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}
