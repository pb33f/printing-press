package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pb33f/doctor/printingpress"
	ppconfig "github.com/pb33f/doctor/printingpress/config"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/terminal"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func TestRootCommand_NoArgsShowsWelcome(t *testing.T) {
	app, stdout, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs(nil)

	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "https://pb33f.io/printing-press/")
	assert.Contains(t, stdout.String(), "Render OpenAPI and AsyncAPI docs")
	assert.Contains(t, stdout.String(), commandName+" ./openapi.yaml")
	assert.Contains(t, stdout.String(), commandName+" ./asyncapi.yaml")
}

func TestRootCommand_HelpMentionsOpenAPIAndAsyncAPI(t *testing.T) {
	app, stdout, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--help"})

	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "OpenAPI and AsyncAPI docs")
}

func TestRootCommand_HelpIncludesDebugFlag(t *testing.T) {
	app, stdout, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--help"})

	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "--debug")
	assert.Contains(t, stdout.String(), "--config")
	assert.Contains(t, stdout.String(), "--site-theme")
	assert.Contains(t, stdout.String(), "corporate")
	assert.Contains(t, stdout.String(), "--build-mode")
	assert.Contains(t, stdout.String(), "--max-pools")
	assert.Contains(t, stdout.String(), "--workers-per-pool")
	assert.Contains(t, stdout.String(), "--max-pattern-repeat-budget")
	assert.Contains(t, stdout.String(), "--max-generated-string-bytes")
	assert.Contains(t, stdout.String(), "--max-generated-mock-bytes")
	assert.Contains(t, stdout.String(), "--disable-skipped-rendering")
	assert.Contains(t, stdout.String(), "--catalog-title")
	assert.Contains(t, stdout.String(), "--footer-url")
	assert.Contains(t, stdout.String(), "--footer-link-title")
	assert.Contains(t, stdout.String(), "--footer-content")
	assert.Contains(t, stdout.String(), "--no-footer")
	assert.Contains(t, stdout.String(), "--disable-export")
	assert.Contains(t, stdout.String(), "--include-spec")
	assert.Contains(t, stdout.String(), "--vacuum-report")
	assert.Contains(t, stdout.String(), "--stdin")
	assert.Contains(t, stdout.String(), "--metrics")
	assert.Contains(t, stdout.String(), "stream build logs live")
}

func TestRootCommand_VersionCommandPrintsVersion(t *testing.T) {
	app, stdout, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"version"})

	require.NoError(t, cmd.Execute())
	assert.Equal(t, "test\n", stdout.String())
}

func TestRootCommand_VersionCommandVerbosePrintsBuildMetadata(t *testing.T) {
	app, stdout, _ := newTestApplication(t)
	app.info = BuildInfo{
		Version:   "v0.0.1",
		Commit:    "abc1234",
		Date:      "Tue, 08 Apr 2026 12:00:00 EDT",
		GoVersion: "go1.26.0",
		Modified:  true,
	}
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"version", "--verbose"})

	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "version: v0.0.1")
	assert.Contains(t, stdout.String(), "commit: abc1234")
	assert.Contains(t, stdout.String(), "date: Tue, 08 Apr 2026 12:00:00 EDT")
	assert.Contains(t, stdout.String(), "go: go1.26.0")
	assert.Contains(t, stdout.String(), "modified: true")
}

func TestRootCommand_DefaultBuildWritesAllOutputs(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, stdout, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	assert.FileExists(t, filepath.Join(outputDir, "index.html"))
	assert.FileExists(t, filepath.Join(outputDir, "llms.txt"))
	assert.FileExists(t, filepath.Join(outputDir, "bundle.json"))
	assert.FileExists(t, filepath.Join(outputDir, "data", "nav.js"))
	assert.NoFileExists(t, filepath.Join(outputDir, "data", "nav.json"))
	assert.NoFileExists(t, filepath.Join(outputDir, "static", "printing-press-shared.js"))
	assert.NoFileExists(t, filepath.Join(outputDir, "static", "printing-press-shared.json"))
	assert.Contains(t, stdout.String(), "Output")
	assert.Contains(t, stdout.String(), outputDir)
	assert.Contains(t, stdout.String(), "render complete")
}

func TestRootCommand_FooterFlagsConfigureHTMLFooter(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{
		"--no-logo",
		"--no-llm",
		"--no-json",
		"--output", outputDir,
		"--footer-url", "https://example.com/docs",
		"--footer-link-title", "Docs made by the press",
		"--footer-content", "Generated by API Docs",
		specPath,
	})

	require.NoError(t, cmd.Execute())

	indexBytes, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(indexBytes), `<footer class="pb33f-footer fluid"><a href="https://example.com/docs" title="Docs made by the press">Docs made by the press</a><span class="generated-timestamp">Generated by API Docs</span></footer>`)
}

func TestRootCommand_NoFooterFlagDisablesHTMLFooter(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--no-llm", "--no-json", "--output", outputDir, "--no-footer", specPath})

	require.NoError(t, cmd.Execute())

	indexBytes, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.NotContains(t, string(indexBytes), `<footer class="pb33f-footer`)
}

func TestRootCommand_ConfigDisablesHTMLFooter(t *testing.T) {
	projectDir := t.TempDir()
	specPath := writeSingleFileSpec(t, projectDir)
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "printing-press.yaml"), []byte(`
output: ./site
noLLM: true
noJSON: true
footer:
  enabled: false
`), 0o644))
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", specPath})

	require.NoError(t, cmd.Execute())

	indexBytes, err := os.ReadFile(filepath.Join(projectDir, "site", "index.html"))
	require.NoError(t, err)
	assert.NotContains(t, string(indexBytes), `<footer class="pb33f-footer`)
}

func TestRootCommand_VacuumReportAttemptsReportLoad(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	reportPath := filepath.Join(t.TempDir(), "report.json")
	require.NoError(t, os.WriteFile(reportPath, []byte(`{}`), 0o644))
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--vacuum-report", reportPath, specPath})

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to load lint report")
}

func TestRootCommand_VacuumReportPathRendersDiagnostics(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	reportPath := filepath.Join(t.TempDir(), "report.json")
	require.NoError(t, os.WriteFile(reportPath, []byte(sealedVacuumReportJSON), 0o644))
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--output", outputDir, "--vacuum-report", reportPath, specPath})

	require.NoError(t, cmd.Execute())
	assert.FileExists(t, filepath.Join(outputDir, "diagnostics.html"))
}

func TestRootCommand_StdinVacuumReportRendersDiagnostics(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--output", outputDir, "--stdin", specPath})
	cmd.SetIn(strings.NewReader(sealedVacuumReportJSON))

	require.NoError(t, cmd.Execute())
	assert.FileExists(t, filepath.Join(outputDir, "diagnostics.html"))
}

func TestRootCommand_StdinVacuumReportRejectsPathReport(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	reportPath := filepath.Join(t.TempDir(), "report.json")
	require.NoError(t, os.WriteFile(reportPath, []byte(sealedVacuumReportJSON), 0o644))
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--stdin", "--vacuum-report", reportPath, specPath})
	cmd.SetIn(strings.NewReader(sealedVacuumReportJSON))

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to load lint report")
	assert.Contains(t, err.Error(), "use either --stdin or --vacuum-report")
}

func TestRootCommand_StdinVacuumReportRequiresSpecArgument(t *testing.T) {
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--stdin"})
	cmd.SetIn(strings.NewReader(sealedVacuumReportJSON))

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected exactly one spec path")
}

func TestRootCommand_DebugStreamsActivityLogs(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, stderr := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--debug", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	assert.Contains(t, stderr.String(), "indexing rolodex")
	assert.Contains(t, stderr.String(), "building v3 model")
	assert.Contains(t, stderr.String(), "JSON complete")
}

func TestRootCommand_DefaultBasePathUsesSpecDirectory(t *testing.T) {
	specPath := writeSplitSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	assert.FileExists(t, filepath.Join(outputDir, "models", "schemas", "widget.json"))
}

func TestRootCommand_LocalSpecPathIsForwardedToSourceMetadata(t *testing.T) {
	specDir := t.TempDir()
	specPath := filepath.Join(specDir, "sailpoint.yaml")
	require.NoError(t, os.WriteFile(specPath, []byte(singleFileSpecYAML), 0o644))
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	llmBytes, err := os.ReadFile(filepath.Join(outputDir, "operations", "list-burgers.md"))
	require.NoError(t, err)
	assert.Contains(t, string(llmBytes), filepath.Base(specPath)+":")
	assert.NotContains(t, string(llmBytes), "openapi.yaml:")
}

func TestRootCommand_SkipFlags(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		present []string
		absent  []string
	}{
		{
			name:    "skip html",
			args:    []string{"--no-logo", "--no-html"},
			present: []string{"llms.txt", "bundle.json"},
			absent:  []string{"index.html"},
		},
		{
			name:    "skip llm",
			args:    []string{"--no-logo", "--no-llm"},
			present: []string{"index.html", "bundle.json"},
			absent:  []string{"llms.txt"},
		},
		{
			name:    "skip json",
			args:    []string{"--no-logo", "--no-json"},
			present: []string{"index.html", "llms.txt"},
			absent:  []string{"bundle.json"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			specPath := writeSingleFileSpec(t, t.TempDir())
			outputDir := filepath.Join(t.TempDir(), "site")
			app, _, _ := newTestApplication(t)

			cmd := app.newRootCommand()
			args := append(append([]string{}, tt.args...), "--output", outputDir, specPath)
			cmd.SetArgs(args)

			require.NoError(t, cmd.Execute())
			for _, path := range tt.present {
				assert.FileExists(t, filepath.Join(outputDir, path))
			}
			for _, path := range tt.absent {
				assert.NoFileExists(t, filepath.Join(outputDir, path))
			}
		})
	}
}

func TestRootCommand_RemoteSpecBuilds(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, singleFileSpecYAML)
	}))
	defer server.Close()

	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--output", outputDir, server.URL + "/openapi.yaml"})

	require.NoError(t, cmd.Execute())
	assert.FileExists(t, filepath.Join(outputDir, "index.html"))
	assert.FileExists(t, filepath.Join(outputDir, "bundle.json"))
}

func TestRootCommand_DirectoryBuildWritesAggregateOutputs(t *testing.T) {
	repoRoot := writeAggregateRepo(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, stdout, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--output", outputDir, repoRoot})

	require.NoError(t, cmd.Execute())
	assert.FileExists(t, filepath.Join(outputDir, "index.html"))
	assert.NoFileExists(t, filepath.Join(outputDir, "services", "users", "index.html"))
	assert.NoFileExists(t, filepath.Join(outputDir, "services", "users", "versions", "v2", "index.html"))
	matches, err := filepath.Glob(filepath.Join(outputDir, "services", "users", "versions", "v2", "specs", "*", "index.html"))
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.FileExists(t, filepath.Join(outputDir, "llms.txt"))
	assert.FileExists(t, filepath.Join(outputDir, "bundle.json"))
	assert.Contains(t, stdout.String(), "services")
	assert.Contains(t, stdout.String(), "specs")
}

func TestRootCommand_DirectoryBuildIncludeSpecWritesContractAssets(t *testing.T) {
	repoRoot := writeAggregateRepo(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--no-llm", "--no-json", "--include-spec", "--output", outputDir, repoRoot})

	require.NoError(t, cmd.Execute())
	indexMatches, err := filepath.Glob(filepath.Join(outputDir, "services", "users", "versions", "v2", "specs", "*", "index.html"))
	require.NoError(t, err)
	require.Len(t, indexMatches, 1)
	assert.FileExists(t, filepath.Join(filepath.Dir(indexMatches[0]), "spec", "usersv2.yaml"))
}

func TestRootCommand_DirectoryBuildDefaultsOutputToWorkingDirectory(t *testing.T) {
	repoRoot := writeAggregateRepo(t, t.TempDir())
	workDir := t.TempDir()
	t.Chdir(workDir)

	app, stdout, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", repoRoot})

	require.NoError(t, cmd.Execute())

	outputDir := filepath.Join(workDir, "api-docs")
	assert.FileExists(t, filepath.Join(outputDir, "index.html"))
	matches, err := filepath.Glob(filepath.Join(outputDir, "services", "users", "versions", "v2", "specs", "*", "index.html"))
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Contains(t, stdout.String(), outputDir)
}

func TestRootCommand_CatalogTitleFlagOverridesAggregateTitle(t *testing.T) {
	repoRoot := writeAggregateRepo(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--output", outputDir, "--title", "Single API Title", "--catalog-title", "CLI Catalog", repoRoot})

	require.NoError(t, cmd.Execute())
	indexBytes, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(indexBytes), `<title>CLI Catalog</title>`)
	assert.Contains(t, string(indexBytes), `<span class="name"><a href="index.html">CLI Catalog</a></span>`)
	assert.NotContains(t, string(indexBytes), `<title>Single API Title</title>`)
}

func TestRootCommand_LoadsAggregateConfigFromTargetDirectory(t *testing.T) {
	repoRoot := t.TempDir()
	writeAggregateSpecFile(t, repoRoot, "services/users/src/specs/usersv1.yaml", "Users API", "v1")
	writeAggregateSpecFile(t, repoRoot, "services/ignored/specs/ignored.yaml", "Ignore Me", "v1")
	configPath := filepath.Join(repoRoot, "printing-press.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(`
title: Repo Catalog
output: ./site-output
scan:
  ignoreRules:
    - services/ignored/**
grouping:
  displayNameOverrides:
    - pattern: services/users/**
      value: Customer API
footer:
  url: https://example.com/catalog
  linkTitle: Catalog generated by printing press
  content: Generated by Platform Docs
`), 0o644))

	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", repoRoot})

	require.NoError(t, cmd.Execute())

	outputDir := filepath.Join(repoRoot, "site-output")
	assert.FileExists(t, filepath.Join(outputDir, "index.html"))
	assert.NoFileExists(t, filepath.Join(outputDir, "services", "ignored"))

	indexBytes, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(indexBytes), "Repo Catalog")
	assert.Contains(t, string(indexBytes), "Customer API")
	assert.Contains(t, string(indexBytes), `<footer class="pb33f-footer fluid"><a href="https://example.com/catalog" title="Catalog generated by printing press">Catalog generated by printing press</a><span class="generated-timestamp">Generated by Platform Docs</span></footer>`)
	assert.NotContains(t, string(indexBytes), "Ignore Me")
}

func TestRootCommand_TrainTravelExampleGroupsHTTPAndEventContracts(t *testing.T) {
	configPath, err := filepath.Abs(filepath.Join("..", "examples", "train-travel-catalog", "printing-press.yaml"))
	require.NoError(t, err)
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, stderr := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{
		"--config", configPath,
		"--output", outputDir,
		"--no-logo",
		"--no-llm",
		"--no-json",
		"--debug",
	})

	require.NoError(t, cmd.Execute())

	const latestBookingsAPI = "services/bookings/versions/v2/specs/bookings-api/index.html"
	indexBytes, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(indexBytes), `href="`+latestBookingsAPI+`">Bookings API</a>`)

	apiBytes, err := os.ReadFile(filepath.Join(outputDir, filepath.FromSlash(latestBookingsAPI)))
	require.NoError(t, err)
	apiHTML := string(apiBytes)
	assert.Contains(t, apiHTML, ">API overview</a>")
	assert.Contains(t, apiHTML, "HTTP API")
	assert.Contains(t, apiHTML, "Published Events")
	assert.Contains(t, apiHTML, "Consumed Events")

	for _, relPath := range []string{
		"services/bookings/versions/v1/specs/bookings-published-events/index.html",
		"services/bookings/versions/v1/specs/bookings-consumed-events/index.html",
	} {
		eventBytes, readErr := os.ReadFile(filepath.Join(outputDir, filepath.FromSlash(relPath)))
		require.NoError(t, readErr)
		assert.Contains(t, string(eventBytes), ">Event overview</a>", relPath)
		assert.Contains(t, string(eventBytes), "HTTP API", relPath)
		assert.Contains(t, string(eventBytes), "Published Events", relPath)
		assert.Contains(t, string(eventBytes), "Consumed Events", relPath)
	}

	serviceEntries, err := os.ReadDir(filepath.Join(outputDir, "services"))
	require.NoError(t, err)
	serviceNames := make([]string, 0, len(serviceEntries))
	for _, entry := range serviceEntries {
		if entry.IsDir() {
			serviceNames = append(serviceNames, entry.Name())
		}
	}
	assert.ElementsMatch(t, []string{"bookings", "payments", "stations", "trips"}, serviceNames)
	assert.NotContains(t, stderr.String(), "configured service identity metadata pointers did not resolve")
}

func TestBuildAggregateConfig_UsesCatalogTitleFlag(t *testing.T) {
	cfg := buildAggregateConfig("/tmp/repo", "/tmp/site", printingpress.HTMLAssetModePortable, &rootOptions{
		title:        "Single API Title",
		catalogTitle: "Catalog Title",
	}, nil)

	assert.Equal(t, "Catalog Title", cfg.Title)
}

func TestBuildAggregateConfig_PropagatesDisableSkippedRendering(t *testing.T) {
	cfg := buildAggregateConfig("/tmp/repo", "/tmp/site", printingpress.HTMLAssetModePortable, &rootOptions{
		disableSkippedRendering: true,
	}, nil)

	assert.True(t, cfg.DisableSkippedRendering)
}

func TestBuildAggregateConfig_PropagatesMockGenerationLimits(t *testing.T) {
	cfg := buildAggregateConfig("/tmp/repo", "/tmp/site", printingpress.HTMLAssetModePortable, &rootOptions{
		maxPatternRepeatBudget:             7,
		maxGeneratedStringBytes:            2048,
		maxGeneratedMockBytes:              32768,
		llmAggregateSpecSizeThresholdBytes: 1024,
		llmMaxAggregateFileBytes:           2048,
		llmGenerateMonoliths:               "never",
	}, nil)

	assert.Equal(t, 7, cfg.MaxPatternRepeatBudget)
	assert.Equal(t, 2048, cfg.MaxGeneratedStringBytes)
	assert.Equal(t, 32768, cfg.MaxGeneratedMockBytes)
	assert.Equal(t, int64(1024), cfg.LLMAggregateSpecSizeThresholdBytes)
	assert.Equal(t, int64(2048), cfg.LLMMaxAggregateFileBytes)
	assert.Equal(t, "never", cfg.LLMGenerateMonoliths)
}

func TestBuildAggregateConfig_LoadsDisableSkippedRenderingFromConfig(t *testing.T) {
	cfg := buildAggregateConfig("/tmp/repo", "/tmp/site", printingpress.HTMLAssetModePortable, &rootOptions{}, &ppconfig.File{
		Build: ppconfig.BuildConfig{
			DisableSkippedRendering: true,
		},
	})

	assert.True(t, cfg.DisableSkippedRendering)
}

func TestBuildAggregateConfig_CarriesBrandAndBuildTarget(t *testing.T) {
	cfg := buildAggregateConfig("/tmp/repo", "/tmp/site", printingpress.HTMLAssetModePortable, &rootOptions{}, &ppconfig.File{
		Logo:        "logo.svg",
		HeaderLinks: []ppconfig.HeaderLinkConfig{{Label: "Status", Href: "https://status.example.com"}},
		Scan:        ppconfig.ScanConfig{Include: []string{"**/*.yaml"}},
	})
	require.NotNil(t, cfg.Brand)
	assert.Equal(t, "logo.svg", cfg.Brand.Logo)
	assert.Equal(t, []string{"**/*.yaml"}, cfg.Include)

	applyBuildTarget(cfg, printingpress.BuildTarget{Directory: true, Root: "/tmp/repo", Include: []string{"openapi.yaml"}, SiteKind: ppmodel.SiteKindDocs})
	assert.Equal(t, []string{"openapi.yaml"}, cfg.Include, "a spec file with docs builds only that spec")
	assert.Equal(t, ppmodel.SiteKindDocs, cfg.SiteKind)

	applyBuildTarget(cfg, printingpress.BuildTarget{Directory: true, Root: "/tmp/repo"})
	assert.Equal(t, []string{"openapi.yaml"}, cfg.Include, "an empty target include leaves the config's include alone")
	assert.Empty(t, cfg.SiteKind)
}

func TestRootSiteConfig(t *testing.T) {
	cmd := (&application{}).newRootCommand()
	file := &ppconfig.File{Site: ppconfig.SiteConfig{
		TryIt: true,
		Mode:  "docs", Theme: "simple", Nav: "guides/nav.yaml",
		Layouts: "layouts", AppURL: "https://app.example.org",
		URLs: "file", URL: "https://docs.example.org",
	}}
	opts := &rootOptions{}
	applyConfigToRootOptions(cmd, opts, file)
	cfg := buildAggregateConfig("/apis", "/site", "hosted", opts, file)
	assert.Equal(t, "docs", opts.mode)
	assert.Equal(t, "simple", cfg.Theme)
	assert.Equal(t, "guides/nav.yaml", cfg.NavPath)
	assert.Equal(t, "layouts", cfg.SiteLayouts)
	assert.True(t, cfg.TryIt)
	assert.Equal(t, "https://app.example.org", cfg.AppURL)
	assert.Equal(t, "file", cfg.URLs)
	assert.Equal(t, "https://docs.example.org", cfg.SiteURL)

	require.NoError(t, cmd.Flags().Set("try-it", "false"))
	opts.tryIt = false
	require.NoError(t, cmd.Flags().Set("site-theme", "pb33f"))
	opts.siteTheme = "pb33f"
	applyConfigToRootOptions(cmd, opts, file)
	assert.False(t, opts.tryIt)
	assert.Equal(t, "pb33f", opts.siteTheme)
}

func TestRootCommand_PublishedUploadForm(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "printing-press.yaml")
	const spec = `openapi: 3.1.0
info: {title: Notes, version: 1.0.0}
paths:
  /attachments:
    post:
      operationId: attach
      requestBody:
        content:
          multipart/form-data:
            schema:
              allOf:
                - $ref: '#/components/schemas/Upload'
                - type: object
                  properties:
                    note: {type: string}
      responses:
        '201': {description: Attached}
components:
  schemas:
    Upload:
      type: object
      required: [files]
      properties:
        files: {$ref: '#/components/schemas/Files'}
        category: {$ref: '#/components/schemas/Category'}
    Files: {type: array, items: {type: string, format: binary}}
    Category: {type: string, enum: [draft, final]}
`
	require.NoError(t, os.WriteFile(filepath.Join(root, "openapi.yaml"), []byte(spec), 0o644))
	render := func(site string, flags ...string) string {
		t.Helper()
		require.NoError(t, os.WriteFile(config, []byte("site:\n  mode: docs\n  theme: corporate\n"+site), 0o644))
		out := t.TempDir()
		app, _, _ := newTestApplication(t)
		cmd := app.newRootCommand()
		cmd.SetArgs(append([]string{"--no-logo", "--publish", "--config", config, "--no-json", "--no-llm", "-o", out, root}, flags...))
		require.NoError(t, cmd.Execute())
		paths, err := filepath.Glob(filepath.Join(out, "services", "*", "versions", "*", "specs", "*", "operations", "attach.html"))
		require.NoError(t, err)
		require.Len(t, paths, 1)
		page, err := os.ReadFile(paths[0])
		require.NoError(t, err)
		return string(page)
	}
	const action = `<pp-try-it data-operation="`
	const enabled = "  tryIt: true\n"
	assert.False(t, strings.Contains(render(""), "<pp-try-it"), "off by default")
	assert.False(t, strings.Contains(render(enabled, "--try-it=false"), "<pp-try-it"), "flag overrides the site")
	_, rest, found := strings.Cut(render(enabled), action)
	require.True(t, found, "hosted operation must expose the configured editor")
	attr, _, found := strings.Cut(rest, `"`)
	require.True(t, found)
	var operation struct {
		Bodies []struct{ FormSchema string }
	}
	require.NoError(t, json.Unmarshal([]byte(html.UnescapeString(attr)), &operation))
	require.Len(t, operation.Bodies, 1)
	var form struct {
		Required   []string
		Properties struct {
			Files struct {
				Type  string
				Items struct{ Format string }
			}
			Category struct{ Enum []string }
			Note     struct{ Type string }
		}
	}
	require.NoError(t, json.Unmarshal([]byte(operation.Bodies[0].FormSchema), &form))
	assert.Equal(t, []string{"files"}, form.Required)
	assert.Equal(t, "array", form.Properties.Files.Type)
	assert.Equal(t, "binary", form.Properties.Files.Items.Format)
	assert.Equal(t, []string{"draft", "final"}, form.Properties.Category.Enum)
	assert.Equal(t, "string", form.Properties.Note.Type)
}

func TestRootCommand_SpecKeepsOperationURLsAndLinksGuideMarkdown(t *testing.T) {
	root := t.TempDir()
	spec := writeSingleFileSpec(t, root)
	require.NoError(t, os.Mkdir(filepath.Join(root, "docs"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "docs", "setup.md"), []byte("# Setup\n"), 0o644))

	for _, htmlOnly := range []bool{false, true} {
		out := t.TempDir()
		app, _, _ := newTestApplication(t)
		cmd := app.newRootCommand()
		cmd.SetArgs([]string{"--no-logo", "--publish", "--no-json", fmt.Sprintf("--no-llm=%t", htmlOnly), "-o", out, spec})
		require.NoError(t, cmd.Execute())
		assert.FileExists(t, filepath.Join(out, "operations", "list-burgers.html"))
		guide, err := os.ReadFile(filepath.Join(out, "setup.html"))
		require.NoError(t, err)
		assert.Equal(t, !htmlOnly, fileExists(filepath.Join(out, "setup.md")))
		assert.Equal(t, !htmlOnly, bytes.Contains(guide, []byte(`href="setup.md"`)), "first build, HTML only = %t", htmlOnly)
	}
}

func TestRootCommand_MarkdownOnlyGuideIncludesMedia(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeAggregateSpecFile(t, root, "services/notes/openapi.yaml", "Notes", "1.0.0")
	docs := filepath.Join(root, "docs")
	require.NoError(t, os.Mkdir(docs, 0o755))
	const guide = "---\naudience: agents\n---\n# Start\n\n![diagram](diagram.svg)\n"
	require.NoError(t, os.WriteFile(filepath.Join(docs, "start.md"), []byte(guide), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(docs, "diagram.svg"), []byte("<svg/>"), 0o644))

	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--mode", "docs", "--no-html", "--no-json", "-o", out, root})
	require.NoError(t, cmd.Execute())
	// A docs site writes a page as the index of its own folder.
	md, err := os.ReadFile(filepath.Join(out, "start", "index.md"))
	require.NoError(t, err)
	_, link, found := strings.Cut(string(md), "![diagram](")
	require.True(t, found)
	name, _, found := strings.Cut(link, ")")
	require.True(t, found)
	image, err := os.ReadFile(filepath.Join(out, "start", filepath.FromSlash(name)))
	require.NoError(t, err)
	assert.Equal(t, "<svg/>", string(image))
	assert.NoFileExists(t, filepath.Join(out, "index.html"))
}

func TestBuildAggregateConfig_PropagatesServiceIdentityAndContractRoles(t *testing.T) {
	fileConfig := &ppconfig.File{
		Grouping: ppconfig.GroupingConfig{
			ServiceIdentity: ppconfig.ServiceIdentityConfig{
				MetadataPointers:           []string{"/info/x-owner/service", "/info/x-service"},
				StripPrefixes:              []string{"platform-"},
				StripSuffixes:              []string{"-api"},
				PreferOpenAPISlug:          true,
				MetadataOptionalForOpenAPI: true,
			},
			ContractRoles: []ppconfig.ContractRoleRule{
				{Pattern: "**/openapi.yaml", Role: "http-api", ContractID: "http-api", Default: true},
				{Pattern: "**/events/*.yaml", Role: "not-validated-here", ContractID: "events"},
			},
		},
	}

	cfg := buildAggregateConfig("/tmp/repo", "/tmp/site", printingpress.HTMLAssetModePortable, &rootOptions{}, fileConfig)

	assert.Equal(t, printingpress.AggregateServiceIdentityConfig{
		MetadataPointers:           []string{"/info/x-owner/service", "/info/x-service"},
		StripPrefixes:              []string{"platform-"},
		StripSuffixes:              []string{"-api"},
		PreferOpenAPISlug:          true,
		MetadataOptionalForOpenAPI: true,
	}, cfg.ServiceIdentity)
	assert.Equal(t, []printingpress.AggregateContractRoleRule{
		{Pattern: "**/openapi.yaml", Role: "http-api", ContractID: "http-api", Default: true},
		{Pattern: "**/events/*.yaml", Role: "not-validated-here", ContractID: "events"},
	}, cfg.ContractRoles)

	fileConfig.Grouping.ServiceIdentity.MetadataPointers[0] = "/changed"
	fileConfig.Grouping.ServiceIdentity.StripPrefixes[0] = "changed-"
	fileConfig.Grouping.ServiceIdentity.StripSuffixes[0] = "-changed"
	fileConfig.Grouping.ServiceIdentity.MetadataOptionalForOpenAPI = false
	fileConfig.Grouping.ContractRoles[0].Pattern = "changed"
	assert.Equal(t, "/info/x-owner/service", cfg.ServiceIdentity.MetadataPointers[0])
	assert.Equal(t, "platform-", cfg.ServiceIdentity.StripPrefixes[0])
	assert.Equal(t, "-api", cfg.ServiceIdentity.StripSuffixes[0])
	assert.True(t, cfg.ServiceIdentity.MetadataOptionalForOpenAPI)
	assert.Equal(t, "**/openapi.yaml", cfg.ContractRoles[0].Pattern)
}

func TestIncludeSpecFlowsFromConfigToAggregate(t *testing.T) {
	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	opts := &rootOptions{}
	fileConfig := &ppconfig.File{IncludeSpec: true}

	applyConfigToRootOptions(cmd, opts, fileConfig)
	cfg := buildAggregateConfig("/tmp/repo", "/tmp/site", printingpress.HTMLAssetModePortable, opts, fileConfig)

	assert.True(t, opts.includeSpec)
	assert.True(t, cfg.IncludeSpec)
}

func TestIncludeSpecConfigCanBeDisabledByFlag(t *testing.T) {
	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	require.NoError(t, cmd.Flags().Set("include-spec", "false"))
	opts := &rootOptions{}

	applyConfigToRootOptions(cmd, opts, &ppconfig.File{IncludeSpec: true})

	assert.False(t, opts.includeSpec)
}

func TestBuildAggregateConfig_LoadsMockGenerationLimitsFromConfig(t *testing.T) {
	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	opts := &rootOptions{}
	fileConfig := &ppconfig.File{
		Build: ppconfig.BuildConfig{
			MaxPatternRepeatBudget:             9,
			MaxGeneratedStringBytes:            4096,
			MaxGeneratedMockBytes:              65536,
			LLMAggregateSpecSizeThresholdBytes: 8192,
			LLMMaxAggregateFileBytes:           16384,
			LLMGenerateMonoliths:               "always",
		},
	}
	applyConfigToRootOptions(cmd, opts, fileConfig)

	cfg := buildAggregateConfig("/tmp/repo", "/tmp/site", printingpress.HTMLAssetModePortable, opts, fileConfig)

	assert.Equal(t, 9, cfg.MaxPatternRepeatBudget)
	assert.Equal(t, 4096, cfg.MaxGeneratedStringBytes)
	assert.Equal(t, 65536, cfg.MaxGeneratedMockBytes)
	assert.Equal(t, int64(8192), cfg.LLMAggregateSpecSizeThresholdBytes)
	assert.Equal(t, int64(16384), cfg.LLMMaxAggregateFileBytes)
	assert.Equal(t, "always", cfg.LLMGenerateMonoliths)
}

func TestBuildAggregateConfig_PreservesZeroValueMockGenerationLimitOverrides(t *testing.T) {
	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	require.NoError(t, cmd.Flags().Set("max-pattern-repeat-budget", "0"))
	require.NoError(t, cmd.Flags().Set("max-generated-string-bytes", "0"))
	require.NoError(t, cmd.Flags().Set("max-generated-mock-bytes", "0"))
	require.NoError(t, cmd.Flags().Set("llm-aggregate-spec-size-threshold-bytes", "0"))
	require.NoError(t, cmd.Flags().Set("llm-max-aggregate-file-bytes", "0"))
	require.NoError(t, cmd.Flags().Set("llm-generate-monoliths", ""))

	opts := &rootOptions{}
	fileConfig := &ppconfig.File{
		Build: ppconfig.BuildConfig{
			MaxPatternRepeatBudget:             9,
			MaxGeneratedStringBytes:            4096,
			MaxGeneratedMockBytes:              65536,
			LLMAggregateSpecSizeThresholdBytes: 8192,
			LLMMaxAggregateFileBytes:           16384,
			LLMGenerateMonoliths:               "always",
		},
	}
	applyConfigToRootOptions(cmd, opts, fileConfig)

	cfg := buildAggregateConfig("/tmp/repo", "/tmp/site", printingpress.HTMLAssetModePortable, opts, fileConfig)

	assert.Zero(t, cfg.MaxPatternRepeatBudget)
	assert.Zero(t, cfg.MaxGeneratedStringBytes)
	assert.Zero(t, cfg.MaxGeneratedMockBytes)
	assert.Zero(t, cfg.LLMAggregateSpecSizeThresholdBytes)
	assert.Zero(t, cfg.LLMMaxAggregateFileBytes)
	assert.Empty(t, cfg.LLMGenerateMonoliths)
}

func TestApplyConfigToRootOptions_LoadsMockGenerationLimitsAndMetrics(t *testing.T) {
	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	opts := &rootOptions{}

	applyConfigToRootOptions(cmd, opts, &ppconfig.File{
		Metrics: true,
		Build: ppconfig.BuildConfig{
			MaxPatternRepeatBudget:             11,
			MaxGeneratedStringBytes:            8192,
			MaxGeneratedMockBytes:              131072,
			LLMAggregateSpecSizeThresholdBytes: 262144,
			LLMMaxAggregateFileBytes:           524288,
			LLMGenerateMonoliths:               "never",
		},
	})

	assert.Equal(t, 11, opts.maxPatternRepeatBudget)
	assert.Equal(t, 8192, opts.maxGeneratedStringBytes)
	assert.Equal(t, 131072, opts.maxGeneratedMockBytes)
	assert.Equal(t, int64(262144), opts.llmAggregateSpecSizeThresholdBytes)
	assert.Equal(t, int64(524288), opts.llmMaxAggregateFileBytes)
	assert.Equal(t, "never", opts.llmGenerateMonoliths)
	assert.True(t, opts.metrics)
}

func TestRootCommand_NoArgsUsesConfigScanRoot(t *testing.T) {
	projectRoot := t.TempDir()
	scanRoot := filepath.Join(projectRoot, "apis")
	writeAggregateRepo(t, scanRoot)
	require.NoError(t, os.WriteFile(filepath.Join(projectRoot, "printing-press.yaml"), []byte(`
title: Workspace Catalog
scan:
  root: ./apis
output: ./site
`), 0o644))

	t.Chdir(projectRoot)

	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo"})

	require.NoError(t, cmd.Execute())
	assert.FileExists(t, filepath.Join(projectRoot, "site", "index.html"))
}

func TestRootCommand_AggregateDebugLogsPools(t *testing.T) {
	repoRoot := writeAggregateRepo(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, stderr := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--debug", "--output", outputDir, repoRoot})

	require.NoError(t, cmd.Execute())
	assert.Contains(t, stderr.String(), "aggregate pool")
	assert.Contains(t, stderr.String(), "completed_specs")
}

func TestRootCommand_ServeUsesRenderedOutput(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, stdout, _ := newTestApplication(t)

	var servedAddr string
	var servedDir string
	var servedBaseURL string
	var servedOpts staticServerOptions
	app.serveFn = func(addr string, opts staticServerOptions) error {
		servedAddr = addr
		servedDir = opts.Dir
		servedBaseURL = opts.BaseURL
		servedOpts = opts
		_, err := os.Stat(filepath.Join(opts.Dir, "index.html"))
		return err
	}

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--serve", "--port", "9191", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	assert.Equal(t, ":9191", servedAddr)
	assert.Equal(t, outputDir, servedDir)
	assert.Empty(t, servedBaseURL)
	assert.True(t, servedOpts.DisableExport)
	assert.Empty(t, servedOpts.ArchiveDir)
	assert.Empty(t, servedOpts.DiagnosticsArchiveDir)
	assert.Empty(t, servedOpts.LLMArchiveDir)
	assert.Empty(t, servedOpts.DiagnosticsLLMArchiveDir)
	assert.FileExists(t, filepath.Join(outputDir, "data", "nav.json"))
	assert.NoFileExists(t, filepath.Join(outputDir, "data", "nav.js"))
	assert.NoFileExists(t, filepath.Join(outputDir, "static", "printing-press-shared.json"))
	assert.NoFileExists(t, filepath.Join(outputDir, "static", "printing-press-shared.js"))
	indexBytes, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.NotContains(t, string(indexBytes), `data-archive-export-url=`)
	assert.NotContains(t, string(indexBytes), `<div class="host-archive-controls pp-nav-fallback-archive">`)
	assert.Contains(t, stdout.String(), "serving http://127.0.0.1:9191")
}

func TestRootCommand_ServeForwardsBaseURL(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	var servedBaseURL string
	app.serveFn = func(addr string, opts staticServerOptions) error {
		servedBaseURL = opts.BaseURL
		return nil
	}

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--serve", "--base-url", "/docs/", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	assert.Equal(t, "/docs/", servedBaseURL)
	indexBytes, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.NotContains(t, string(indexBytes), `data-archive-export-url=`)
}

func TestRootCommand_IncludeSpecWritesSourceAsset(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--no-llm", "--no-json", "--include-spec", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	assert.FileExists(t, filepath.Join(outputDir, "spec", filepath.Base(specPath)))
}

func TestRootCommand_ConfigIncludeSpecWritesSourceAsset(t *testing.T) {
	projectDir := t.TempDir()
	specPath := writeSingleFileSpec(t, projectDir)
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "printing-press.yaml"), []byte(`
output: ./site
noLLM: true
noJSON: true
includeSpec: true
`), 0o644))
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", specPath})

	require.NoError(t, cmd.Execute())
	assert.FileExists(t, filepath.Join(projectDir, "site", "spec", filepath.Base(specPath)))
}

func TestRootCommand_IncludeSpecFlagFalseOverridesConfig(t *testing.T) {
	projectDir := t.TempDir()
	specPath := writeSingleFileSpec(t, projectDir)
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "printing-press.yaml"), []byte(`
output: ./site
noLLM: true
noJSON: true
includeSpec: true
`), 0o644))
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--include-spec=false", specPath})

	require.NoError(t, cmd.Execute())
	assert.NoDirExists(t, filepath.Join(projectDir, "site", "spec"))
}

func TestRootCommand_RendersAsyncAPI(t *testing.T) {
	projectDir := t.TempDir()
	specPath := filepath.Join(projectDir, "asyncapi.yaml")
	require.NoError(t, os.WriteFile(specPath, []byte(asyncAPISpecYAML), 0o644))
	outputDir := filepath.Join(projectDir, "site")
	app, _, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--no-llm", "--no-json", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	indexBytes, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(indexBytes), "Example Events")
}

func TestRootCommand_ServeDisableExportSkipsArchiveControls(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	var servedOpts staticServerOptions
	app.serveFn = func(addr string, opts staticServerOptions) error {
		servedOpts = opts
		return nil
	}

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--serve", "--disable-export", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	assert.True(t, servedOpts.DisableExport)
	assert.Empty(t, servedOpts.ArchiveDir)
	assert.Empty(t, servedOpts.DiagnosticsArchiveDir)
	assert.Empty(t, servedOpts.LLMArchiveDir)
	assert.Empty(t, servedOpts.DiagnosticsLLMArchiveDir)
	indexBytes, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.NotContains(t, string(indexBytes), `data-archive-export-url=`)
	assert.NotContains(t, string(indexBytes), `<div class="host-archive-controls pp-nav-fallback-archive">`)
}

func TestRootCommand_ConfigDisableExportSkipsArchiveControls(t *testing.T) {
	projectDir := t.TempDir()
	specPath := writeSingleFileSpec(t, projectDir)
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "printing-press.yaml"), []byte(`
output: ./site
serve: true
disableExport: true
`), 0o644))
	app, _, _ := newTestApplication(t)

	var servedOpts staticServerOptions
	app.serveFn = func(addr string, opts staticServerOptions) error {
		servedOpts = opts
		return nil
	}

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", specPath})

	require.NoError(t, cmd.Execute())
	assert.True(t, servedOpts.DisableExport)
	assert.Empty(t, servedOpts.ArchiveDir)
	indexBytes, err := os.ReadFile(filepath.Join(projectDir, "site", "index.html"))
	require.NoError(t, err)
	assert.NotContains(t, string(indexBytes), `data-archive-export-url=`)
	assert.NotContains(t, string(indexBytes), `<div class="host-archive-controls pp-nav-fallback-archive">`)
}

func TestRootCommand_AggregateServeUsesRenderedOutput(t *testing.T) {
	repoRoot := writeAggregateRepo(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, stdout, _ := newTestApplication(t)

	var servedAddr string
	var servedDir string
	var servedBaseURL string
	app.serveFn = func(addr string, opts staticServerOptions) error {
		servedAddr = addr
		servedDir = opts.Dir
		servedBaseURL = opts.BaseURL
		_, err := os.Stat(filepath.Join(opts.Dir, "index.html"))
		return err
	}

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--serve", "--port", "9191", "--output", outputDir, repoRoot})

	require.NoError(t, cmd.Execute())
	assert.Equal(t, ":9191", servedAddr)
	assert.Equal(t, outputDir, servedDir)
	assert.Empty(t, servedBaseURL)
	assert.FileExists(t, filepath.Join(outputDir, "index.html"))
	assert.Contains(t, stdout.String(), "serving http://127.0.0.1:9191")
}

func TestRootCommand_AggregateServeStopsMetricsBeforeServing(t *testing.T) {
	repoRoot := t.TempDir()
	writeAggregateSpecFile(t, repoRoot, "services/users/openapi.yaml", "Users API", "v1")
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)
	metricOutput := &lockedMetricsWriter{}
	app.stderr = metricOutput

	previousInterval := terminal.DefaultRuntimeMetricsInterval
	terminal.DefaultRuntimeMetricsInterval = 20 * time.Millisecond
	t.Cleanup(func() {
		terminal.DefaultRuntimeMetricsInterval = previousInterval
	})

	var metricsAtServeStart int
	var metricsBeforeServeReturn int
	app.serveFn = func(addr string, opts staticServerOptions) error {
		metricsAtServeStart = metricOutput.metricsCount()
		time.Sleep(100 * time.Millisecond)
		metricsBeforeServeReturn = metricOutput.metricsCount()
		return nil
	}

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--metrics", "--serve", "--output", outputDir, repoRoot})

	require.NoError(t, cmd.Execute())
	assert.Greater(t, metricsAtServeStart, 0)
	assert.Equal(t, metricsAtServeStart, metricsBeforeServeReturn)
}

func TestRootCommand_AggregateServeForwardsBaseURL(t *testing.T) {
	repoRoot := writeAggregateRepo(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, _, _ := newTestApplication(t)

	var servedBaseURL string
	app.serveFn = func(addr string, opts staticServerOptions) error {
		servedBaseURL = opts.BaseURL
		return nil
	}

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--serve", "--base-url", "/docs/", "--output", outputDir, repoRoot})

	require.NoError(t, cmd.Execute())
	assert.Equal(t, "/docs/", servedBaseURL)
}

func TestRootCommand_PublishBuildsServedAssetsWithoutStartingServer(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, stdout, _ := newTestApplication(t)

	serverCalled := false
	app.serveFn = func(addr string, opts staticServerOptions) error {
		serverCalled = true
		return nil
	}

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--publish", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	assert.False(t, serverCalled)
	assert.FileExists(t, filepath.Join(outputDir, "data", "nav.json"))
	assert.NoFileExists(t, filepath.Join(outputDir, "data", "nav.js"))
	assert.NoFileExists(t, filepath.Join(outputDir, "static", "printing-press-shared.json"))
	assert.NoFileExists(t, filepath.Join(outputDir, "static", "printing-press-shared.js"))
	assert.NotContains(t, stdout.String(), "serving http://127.0.0.1")
}

func TestRootCommand_NoLogoSuppressesBanner(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	outputDir := filepath.Join(t.TempDir(), "site")
	app, stdout, _ := newTestApplication(t)

	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--output", outputDir, specPath})

	require.NoError(t, cmd.Execute())
	assert.NotContains(t, stdout.String(), "@@@@@@@")
	assert.NotContains(t, stdout.String(), "https://pb33f.io/printing-press/")
}

func TestParseTheme_RogerAlias(t *testing.T) {
	theme, err := parseTheme("roger")
	require.NoError(t, err)
	assert.Equal(t, terminal.ThemeLight, theme)

	theme, err = parseTheme("light")
	require.NoError(t, err)
	assert.Equal(t, terminal.ThemeLight, theme)
}

func TestRootCommand_InvalidInputPathFails(t *testing.T) {
	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "/definitely/not/here.yaml"})

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read spec")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestRootCommand_AllOutputsDisabledFails(t *testing.T) {
	specPath := writeSingleFileSpec(t, t.TempDir())
	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"--no-logo", "--no-html", "--no-llm", "--no-json", specPath})

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "all output types are disabled")
}

func newTestApplication(t *testing.T) (*application, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	app := newApplication(BuildInfo{Version: "test", Date: "Tue, 08 Apr 2026 12:00:00 EDT"})
	app.stdout = stdout
	app.stderr = stderr
	return app, stdout, stderr
}

type lockedMetricsWriter struct {
	mu      sync.Mutex
	buffer  bytes.Buffer
	metrics int
}

func (w *lockedMetricsWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.metrics += strings.Count(string(p), "METRICS")
	return w.buffer.Write(p)
}

func (w *lockedMetricsWriter) metricsCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.metrics
}

func writeSingleFileSpec(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "openapi.yaml")
	require.NoError(t, os.WriteFile(path, []byte(singleFileSpecYAML), 0o644))
	return path
}

func writeSplitSpec(t *testing.T, dir string) string {
	t.Helper()
	main := filepath.Join(dir, "openapi.yaml")
	schemas := filepath.Join(dir, "schemas.yaml")
	require.NoError(t, os.WriteFile(main, []byte(splitSpecYAML), 0o644))
	require.NoError(t, os.WriteFile(schemas, []byte(splitSchemasYAML), 0o644))
	return main
}

func writeAggregateRepo(t *testing.T, root string) string {
	t.Helper()
	writeAggregateSpecFile(t, root, "services/users/src/specs/usersv1.yaml", "Users API", "v1")
	writeAggregateSpecFile(t, root, "services/users/src/specs/usersv2.yaml", "Users API", "v2")
	writeAggregateSpecFile(t, root, "services/auditing/src/specs/auditing.yaml", "Auditing API", "1.0.0")
	return root
}

func writeAggregateSpecFile(t *testing.T, root, relPath, title, version string) string {
	t.Helper()
	absPath := filepath.Join(root, relPath)
	require.NoError(t, os.MkdirAll(filepath.Dir(absPath), 0o755))
	spec := fmt.Sprintf(`openapi: 3.1.0
info:
  title: %s
  version: %s
paths:
  /health:
    get:
      operationId: listHealth
      responses:
        '200':
          description: ok
components:
  schemas:
    Status:
      type: object
      properties:
        ok:
          type: boolean
`, title, version)
	require.NoError(t, os.WriteFile(absPath, []byte(spec), 0o644))
	return absPath
}

const singleFileSpecYAML = `openapi: 3.1.0
info:
  title: Burger API
  version: 1.0.0
paths:
  /burgers:
    get:
      operationId: listBurgers
      summary: List burgers
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema:
                type: array
                items:
                  $ref: '#/components/schemas/Burger'
components:
  schemas:
    Burger:
      type: object
      required:
        - id
      properties:
        id:
          type: string
        name:
          type: string
`

const asyncAPISpecYAML = `asyncapi: 3.0.0
info:
  title: Example Events
  version: 1.0.0
channels:
  userSignedUp:
    address: user/signed-up
    messages:
      userSignedUp:
        payload:
          type: object
          properties:
            userId:
              type: string
operations:
  publishUserSignedUp:
    action: send
    channel:
      $ref: '#/channels/userSignedUp'
`

const sealedVacuumReportJSON = `{
  "generated": "2026-04-28T12:00:00Z",
  "resultSet": {
    "results": [
      {
        "message": "Info object should include a description",
        "range": {
          "start": {
            "line": 2,
            "character": 1
          },
          "end": {
            "line": 4,
            "character": 16
          }
        },
        "path": "$.info",
        "ruleId": "info-description",
        "ruleSeverity": "warn"
      }
    ]
  }
}`

const splitSpecYAML = `openapi: 3.1.0
info:
  title: Widget API
  version: 1.0.0
paths:
  /widgets:
    get:
      operationId: listWidgets
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema:
                type: array
                items:
                  $ref: './schemas.yaml#/components/schemas/Widget'
`

const splitSchemasYAML = `components:
  schemas:
    Widget:
      type: object
      properties:
        id:
          type: string
`

func TestRootCommand_TooManyArgsFails(t *testing.T) {
	app, _, _ := newTestApplication(t)
	cmd := app.newRootCommand()
	cmd.SetArgs([]string{"a.yaml", "b.yaml"})

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected exactly one spec path, directory, or URL")
}

func TestRenderCommandError_UsesStyledPrefixAndHint(t *testing.T) {
	app, _, stderr := newTestApplication(t)
	app.renderCommandError(&cliError{
		message: "boom",
		detail:  "something exploded",
		hint:    "try again with one spec",
	}, terminal.PaletteForTheme(terminal.ThemeDark))

	assert.Contains(t, stderr.String(), "✗")
	assert.Contains(t, stderr.String(), "boom")
	assert.Contains(t, stderr.String(), "something exploded")
	assert.Contains(t, stderr.String(), "try again with one spec")
}
