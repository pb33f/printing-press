package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pb33f/doctor/printingpress"
	ppconfig "github.com/pb33f/doctor/printingpress/config"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/terminal"
)

func (a *application) runAggregateBuild(target printingpress.BuildTarget, opts *rootOptions, palette terminal.Palette, fileConfig *ppconfig.File) (err error) {
	scanRoot := target.Root
	if opts.noHTML && opts.noLLM && opts.noJSON {
		return &cliError{
			message: "all output types are disabled",
			hint:    "Leave at least one of HTML, LLM, or JSON enabled.",
		}
	}

	buildStart := time.Now()
	renderMode := terminal.SelectActivityRenderMode(a.stderr, opts.debug)
	loggerSession := terminal.ConfigureBuildLogger(a.stderr, palette, renderMode)
	defer func() {
		loggerSession.Finish(err)
	}()

	a.printBannerIfEnabled(opts, palette)

	scanRenderer := terminal.NewActivityRenderer(renderMode, a.stderr, palette, 1, loggerSession.Logger)
	defer scanRenderer.Close()

	outputDir, err := normalizeAggregateOutputDir(opts.outputDir)
	if err != nil {
		return &cliError{
			message: "unable to resolve output directory",
			detail:  err.Error(),
		}
	}

	assetMode := printingpress.HTMLAssetModePortable
	if opts.publish || opts.serve {
		assetMode = printingpress.HTMLAssetModeServed
	}

	aggregateConfig := buildAggregateConfig(scanRoot, outputDir, assetMode, opts, fileConfig)
	applyBuildTarget(aggregateConfig, target)
	ap, err := printingpress.CreateAggregatePrintingPressFromPath(scanRoot, aggregateConfig)
	if err != nil {
		return &cliError{
			message: "unable to create aggregate printing press",
			detail:  err.Error(),
		}
	}

	catalog, err := runAggregateCatalogStage(scanRenderer, ap)
	if err != nil {
		return &cliError{message: "catalog discovery failed", detail: err.Error()}
	}
	scanRenderer.Close()

	poolRenderer := terminal.NewAggregatePoolRenderer(renderMode, a.stderr, palette, loggerSession.Logger)
	defer poolRenderer.Close()
	var metricsMonitor *terminal.RuntimeMetricsMonitor
	if opts.metrics {
		metricsMonitor = terminal.StartRuntimeMetricsMonitor(buildStart, terminal.DefaultRuntimeMetricsInterval, poolRenderer.ReportRuntimeMetrics)
		defer metricsMonitor.Close()
	}

	stats, err := ap.PrintSelectedOutputs(printingpress.AggregateRenderOptions{
		HTML: !opts.noHTML,
		LLM:  !opts.noLLM,
		JSON: !opts.noJSON,
		ProgressReporter: printingpress.AggregateProgressReporterFunc(func(update printingpress.AggregateProgressUpdate) {
			poolRenderer.Report(update)
		}),
	})
	if err != nil {
		return &cliError{message: "aggregate render failed", detail: err.Error()}
	}
	if metricsMonitor != nil {
		metricsMonitor.Close()
	}

	fileCount, totalBytes, err := terminal.ScanOutputDir(catalog.OutputDir)
	if err != nil {
		return &cliError{message: "unable to scan output directory", detail: err.Error()}
	}

	poolRenderer.Close()
	terminal.PrintAggregateSummary(a.stdout, palette, catalog, stats, nil, nil, time.Since(buildStart), fileCount, totalBytes)

	if opts.serve {
		fmt.Fprintf(a.stdout, "serving http://127.0.0.1:%d from %s\n", opts.port, catalog.OutputDir)
		if err := a.serveFn(fmt.Sprintf(":%d", opts.port), staticServerOptions{
			Dir:           catalog.OutputDir,
			BaseURL:       opts.baseURL,
			DisableExport: opts.disableExport,
		}); err != nil {
			return &cliError{message: "unable to serve rendered output", detail: err.Error()}
		}
	}

	return nil
}

// applyBuildTarget carries what detection decided into the aggregate config:
// the site kind and, for a file in docs mode, the one spec to build.
func applyBuildTarget(cfg *printingpress.AggregatePrintingPressConfig, target printingpress.BuildTarget) {
	if cfg == nil {
		return
	}
	cfg.SiteKind = target.SiteKind
	if len(target.Include) > 0 {
		cfg.Include = append([]string(nil), target.Include...)
	}
}

func buildAggregateConfig(scanRoot, outputDir, assetMode string, opts *rootOptions, fileConfig *ppconfig.File) *printingpress.AggregatePrintingPressConfig {
	catalogTitle := opts.title
	if override := strings.TrimSpace(opts.catalogTitle); override != "" {
		catalogTitle = override
	}

	cfg := &printingpress.AggregatePrintingPressConfig{
		Title:                              catalogTitle,
		Description:                        opts.description,
		ScanRoot:                           scanRoot,
		OutputDir:                          outputDir,
		BaseURL:                            opts.baseURL,
		AssetMode:                          assetMode,
		BuildMode:                          opts.buildMode,
		MaxPools:                           opts.maxPools,
		WorkersPerPool:                     opts.workersPerPool,
		MaxPatternRepeatBudget:             opts.maxPatternRepeatBudget,
		MaxGeneratedStringBytes:            opts.maxGeneratedStringBytes,
		MaxGeneratedMockBytes:              opts.maxGeneratedMockBytes,
		LLMAggregateSpecSizeThresholdBytes: opts.llmAggregateSpecSizeThresholdBytes,
		LLMMaxAggregateFileBytes:           opts.llmMaxAggregateFileBytes,
		LLMGenerateMonoliths:               opts.llmGenerateMonoliths,
		DisableSkippedRendering:            opts.disableSkippedRendering,
		IncludeSpec:                        opts.includeSpec,
		Footer:                             buildFooterConfig(opts),
		Theme:                              opts.siteTheme,
		SiteLayouts:                        opts.siteLayouts,
		TryIt:                              opts.tryIt,
		AppURL:                             opts.siteAppURL,
	}
	if fileConfig == nil {
		return cfg
	}

	cfg.Brand = fileConfig.SiteBrand()
	cfg.NavPath = fileConfig.Site.Nav
	cfg.URLs = fileConfig.Site.URLs
	cfg.SiteURL = fileConfig.Site.URL
	cfg.Include = append([]string(nil), fileConfig.Scan.Include...)
	cfg.IgnoreRules = append([]string(nil), fileConfig.Scan.IgnoreRules...)
	cfg.NoiseSegments = append([]string(nil), fileConfig.Grouping.NoiseSegments...)
	cfg.ServiceOverrides = toAggregateOverrides(fileConfig.Grouping.ServiceOverrides)
	cfg.DisplayNameOverrides = toAggregateOverrides(fileConfig.Grouping.DisplayNameOverrides)
	cfg.VersionOverrides = toAggregateOverrides(fileConfig.Grouping.VersionOverrides)
	cfg.ServiceIdentity = printingpress.AggregateServiceIdentityConfig{
		MetadataPointers:           append([]string(nil), fileConfig.Grouping.ServiceIdentity.MetadataPointers...),
		StripPrefixes:              append([]string(nil), fileConfig.Grouping.ServiceIdentity.StripPrefixes...),
		StripSuffixes:              append([]string(nil), fileConfig.Grouping.ServiceIdentity.StripSuffixes...),
		PreferOpenAPISlug:          fileConfig.Grouping.ServiceIdentity.PreferOpenAPISlug,
		MetadataOptionalForOpenAPI: fileConfig.Grouping.ServiceIdentity.MetadataOptionalForOpenAPI,
	}
	if fileConfig.Grouping.ContractRoles != nil {
		cfg.ContractRoles = make([]printingpress.AggregateContractRoleRule, len(fileConfig.Grouping.ContractRoles))
		for i, rule := range fileConfig.Grouping.ContractRoles {
			cfg.ContractRoles[i] = printingpress.AggregateContractRoleRule{
				Pattern:    rule.Pattern,
				Role:       rule.Role,
				ContractID: rule.ContractID,
				Default:    rule.Default,
			}
		}
	}
	cfg.StateNamespace = fileConfig.State.Namespace
	cfg.StateSQLitePath = fileConfig.State.SQLite.Path
	if cfg.MaxPools == 0 {
		cfg.MaxPools = fileConfig.Build.MaxPools
	}
	if cfg.WorkersPerPool == 0 {
		cfg.WorkersPerPool = fileConfig.Build.WorkersPerPool
	}
	if !cfg.DisableSkippedRendering {
		cfg.DisableSkippedRendering = fileConfig.Build.DisableSkippedRendering
	}
	return cfg
}

func toAggregateOverrides(configs []ppconfig.PathOverride) []printingpress.AggregatePathOverride {
	overrides := make([]printingpress.AggregatePathOverride, 0, len(configs))
	for _, override := range configs {
		if override.Pattern == "" || override.Value == "" {
			continue
		}
		overrides = append(overrides, printingpress.AggregatePathOverride{
			Pattern: override.Pattern,
			Value:   override.Value,
		})
	}
	return overrides
}

func runAggregateCatalogStage(renderer terminal.ActivityRenderer, ap *printingpress.AggregatePrintingPress) (*ppmodel.CatalogSite, error) {
	start := time.Now()
	renderer.UpdateManual("scan", "discovering specs", "running", 0.05, 0, nil)
	catalog, err := ap.PressModel()
	if err != nil {
		renderer.UpdateManual("scan", "spec discovery failed", "failed", 0, time.Since(start), err)
		return nil, err
	}
	renderer.UpdateManual("scan", fmt.Sprintf("discovered %d services across %d specs", len(catalog.Services), countCatalogSpecs(catalog)), "completed", 1, time.Since(start), nil)
	return catalog, nil
}

func runAggregateStage(renderer terminal.ActivityRenderer, stage, task string, run func() (*printingpress.AggregatePressStatistics, error)) (*printingpress.AggregatePressStatistics, error) {
	start := time.Now()
	renderer.UpdateManual(stage, task, "running", 0.15, 0, nil)
	stats, err := run()
	if err != nil {
		renderer.UpdateManual(stage, stage+" failed", "failed", 0, time.Since(start), err)
		return nil, err
	}
	renderer.UpdateManual(stage, stage+" complete", "completed", 1, time.Since(start), nil)
	return stats, nil
}

func countCatalogSpecs(catalog *ppmodel.CatalogSite) int {
	if catalog == nil {
		return 0
	}
	total := 0
	for _, service := range catalog.Services {
		if service == nil {
			continue
		}
		total += service.SpecCount
	}
	return total
}

func aggregateOutputDir(scanRoot string) string {
	return filepath.Join(scanRoot, "api-docs")
}

func normalizeAggregateOutputDir(raw string) (string, error) {
	if raw != "" {
		return normalizeOutputDir(raw)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve working directory: %w", err)
	}
	return filepath.Join(cwd, "api-docs"), nil
}
