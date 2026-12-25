package oracle

import (
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/polestar"
	"github.com/ianweedlun/notthott/head/internal/pipeline/questie"
)

// SynthContext exposes the loaded source layers and statement builder to additive kind synthesizers.
type SynthContext struct {
	Client   *client.Data
	Questie  *questie.Data
	Polestar *polestar.Data
	EGLink   *eglink.Data
	CJBEr    *cjber.Data
	Builder  *builder
}

// AddBase appends a base statement (<kind>:<id>:<prop>:1).
func (s *SynthContext) AddBase(kind string, id int64, prop string, val any, src string) error {
	return s.Builder.addBase(kind, id, prop, val, src)
}

// AddConflict appends a conflict statement (<kind>:<id>:<prop>:cN) and its conflict_with_layer qualifier.
func (s *SynthContext) AddConflict(kind string, id int64, prop, chosenLayer, otherLayer string, otherVal any) error {
	return s.Builder.addConflict(kind, id, prop, chosenLayer, otherLayer, otherVal)
}

// KindSynthesizer emits statements/qualifiers for an additive entity kind.
type KindSynthesizer func(ctx *SynthContext) error

type registeredKind struct {
	name string
	fn   KindSynthesizer
}

var extraKinds []registeredKind

// RegisterKind registers an additive kind synthesizer (typically from an init() in kind_<name>.go).
func RegisterKind(name string, fn KindSynthesizer) {
	extraKinds = append(extraKinds, registeredKind{name: name, fn: fn})
}

// AddStatements appends pre-built statements to the builder.
func (s *SynthContext) AddStatements(stmts []oracle2.StatementInput) {
	s.Builder.stmts = append(s.Builder.stmts, stmts...)
}

// Statements returns the statements accumulated so far in the builder.
func (s *SynthContext) Statements() []oracle2.StatementInput {
	return s.Builder.stmts
}

// TargetBuild returns the active target build string.
func (s *SynthContext) TargetBuild() string {
	return s.Builder.targetBuild
}
