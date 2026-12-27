package oracle

import (
	"os"

	"github.com/ianweedlun/notthott/head/internal/pipeline/breadthimport"
	"github.com/ianweedlun/notthott/head/internal/pipeline/faction"
	"github.com/ianweedlun/notthott/head/internal/pipeline/racepetimport"
	"github.com/ianweedlun/notthott/head/internal/pipeline/reputation"
	"github.com/ianweedlun/notthott/head/internal/pipeline/talentimport"
	"github.com/ianweedlun/notthott/head/internal/pipeline/zone"
)

func resolveClientDBForB(ctx *SynthContext) string {
	if ctx.Client != nil && ctx.Client.Build == "1.60.1.71542" {
		if _, err := os.Stat("/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"); err == nil {
			return "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
		}
	}
	if _, err := os.Stat(zone.DefaultClientDB); err == nil {
		return zone.DefaultClientDB
	}
	return "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
}

func init() {
	RegisterKind("zone", func(ctx *SynthContext) error {
		stmts, err := zone.BuildStatements(zone.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		})
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
	RegisterKind("faction", func(ctx *SynthContext) error {
		stmts, err := faction.BuildStatements(faction.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		}, ctx.Statements())
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
	RegisterKind("reputation", func(ctx *SynthContext) error {
		stmts, err := reputation.BuildStatements(reputation.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		}, ctx.Statements())
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
	RegisterKind("talent_tab", func(ctx *SynthContext) error {
		stmts, err := talentimport.BuildTabStatements(talentimport.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		})
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
	RegisterKind("talent", func(ctx *SynthContext) error {
		stmts, err := talentimport.BuildStatements(talentimport.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		})
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
	RegisterKind("mount", func(ctx *SynthContext) error {
		stmts, err := breadthimport.BuildMountStatements(breadthimport.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		})
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
	RegisterKind("title", func(ctx *SynthContext) error {
		stmts, err := breadthimport.BuildTitleStatements(breadthimport.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		})
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
	RegisterKind("holiday", func(ctx *SynthContext) error {
		stmts, err := breadthimport.BuildHolidayStatements(breadthimport.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		})
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
	RegisterKind("race", func(ctx *SynthContext) error {
		stmts, err := racepetimport.BuildRaceStatements(racepetimport.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		})
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
	RegisterKind("creature_family", func(ctx *SynthContext) error {
		stmts, err := racepetimport.BuildCreatureFamilyStatements(racepetimport.Options{
			ClientDB:    resolveClientDBForB(ctx),
			TargetBuild: ctx.TargetBuild(),
		})
		if err != nil {
			return err
		}
		ctx.AddStatements(stmts)
		return nil
	})
}
