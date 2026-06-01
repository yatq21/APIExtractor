package exporter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"apiextractor/internal/config"
	"apiextractor/internal/core"
	"apiextractor/internal/model"
)

// ExportResults exports a scan result according to the configured output format.
func ExportResults(result model.ScanResult, cfg config.Config) error {
	switch cfg.OutputFormat {
	case "json":
		return exportJSON(result, cfg.OutputPath)
	case "table":
		printTable(result)
		return nil
	default:
		return fmt.Errorf("unsupported output format: %s", cfg.OutputFormat)
	}
}

func printTable(result model.ScanResult) {
	rows := core.BuildExportRows(result)
	fmt.Println("==== APIExtractor Scan Summary ====")
	fmt.Printf("Target      : %s\n", result.TargetURL)
	fmt.Printf("Origin      : %s\n", result.TargetOrigin)
	fmt.Printf("ScanID      : %s\n", result.Meta.ScanID)
	fmt.Printf("Config      : same_origin=%t concurrency=%d timeout=%ds max_resources=%d max_depth=%d\n",
		result.Target.ConfigSummary.SameOrigin,
		result.Target.ConfigSummary.RequestConcurrency,
		result.Target.ConfigSummary.TimeoutSeconds,
		result.Target.ConfigSummary.MaxResources,
		result.Target.ConfigSummary.MaxDepth,
	)
	fmt.Printf("Candidates  : total=%d recovered=%d verified=%d success=%d failed=%d\n",
		result.Summary.CandidateCount,
		result.Summary.RecoveredCount,
		result.Summary.VerifiedAPIs,
		result.Summary.SuccessfulRequests,
		result.Summary.FailedRequests,
	)
	fmt.Printf("Resources   : total=%d analyzed=%d budget_hits=%d js_files=%d\n",
		result.Summary.ResourceCount,
		result.Summary.AnalyzedResourceCount,
		result.Summary.BudgetHitCount,
		result.Summary.JSFileCount,
	)
	highlights := buildHighlights(result)
	if len(highlights) > 0 {
		fmt.Printf("Highlights  : %s\n", strings.Join(highlights, " | "))
	}
	fmt.Println()

	groups := groupRowsByRisk(rows)
	order := []string{"critical", "high", "medium", "low", "info"}
	for _, level := range order {
		items := groups[level]
		if len(items) == 0 {
			continue
		}
		fmt.Printf("---- %s RISK (%d) ----\n", strings.ToUpper(level), len(items))
		for idx, row := range items {
			fmt.Printf("[%d] %s %s\n", idx+1, levelBadge(row.RiskLevel, row.RiskScore), row.URL)
			fmt.Printf("    method=%s status=%d time=%dms size=%d type=%s\n",
				blankDash(row.Method),
				row.StatusCode,
				row.DurationMS,
				row.ResponseSize,
				blankDash(row.ContentType),
			)
			fmt.Printf("    category=%s confidence=%s source=%s\n",
				blankDash(row.Category),
				blankDash(row.Confidence),
				blankDash(row.SourceType),
			)
			if row.RiskTags != "" {
				fmt.Printf("    tags=%s\n", row.RiskTags)
			}
			if row.RiskEvidence != "" {
				fmt.Printf("    evidence=%s\n", shortText(row.RiskEvidence, 220))
			}
			if row.Error != "" {
				fmt.Printf("    error=%s\n", shortText(row.Error, 220))
			}
			if row.CurlCommand != "" {
				fmt.Printf("    curl=%s\n", shortText(row.CurlCommand, 220))
			}
			fmt.Println()
		}
	}
	if len(result.BudgetHits) > 0 {
		fmt.Println("---- BUDGET ----")
		fmt.Printf("BudgetHits: %s\n", strings.Join(result.BudgetHits, ", "))
	}
	if len(result.Summary.ResourceTypeStats) > 0 {
		fmt.Println("---- RESOURCE STATS ----")
		fmt.Printf("ResourceStats: %s\n", formatStats(result.Summary.ResourceTypeStats))
	}
	if len(result.Summary.RiskTagStats) > 0 {
		fmt.Println("---- RISK STATS ----")
		fmt.Printf("RiskStats: %s\n", formatStats(result.Summary.RiskTagStats))
	}
	if len(result.Summary.ErrorTypeStats) > 0 {
		fmt.Println("---- ERROR STATS ----")
		fmt.Printf("ErrorStats: %s\n", formatStats(result.Summary.ErrorTypeStats))
	}
}

func exportJSON(result model.ScanResult, outputPath string) error {
	if outputPath == "" {
		outputPath = "output/result.json"
	}
	result.APIResults = sortAPIResultsByRisk(result.APIResults)
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outputPath, data, 0o644)
}

func shortText(value string, limit int) string {
	if value == "" {
		return "-"
	}
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func formatStats(stats map[string]int) string {
	items := make([]string, 0, len(stats))
	for key, value := range stats {
		items = append(items, fmt.Sprintf("%s=%d", key, value))
	}
	sort.Strings(items)
	return strings.Join(items, ", ")
}

func buildHighlights(result model.ScanResult) []string {
	items := make([]string, 0, 4)
	if result.Summary.RiskTagStats["sensitive_data_possible"] > 0 {
		items = append(items, fmt.Sprintf("sensitive_hits=%d", result.Summary.RiskTagStats["sensitive_data_possible"]))
	}
	if result.Summary.RiskTagStats["unauth_access_possible"] > 0 {
		items = append(items, fmt.Sprintf("unauth_candidates=%d", result.Summary.RiskTagStats["unauth_access_possible"]))
	}
	if result.Summary.RiskTagStats["internal_api_exposed"] > 0 {
		items = append(items, fmt.Sprintf("internal_exposed=%d", result.Summary.RiskTagStats["internal_api_exposed"]))
	}
	if result.Summary.RiskTagStats["swagger_exposed"] > 0 {
		items = append(items, fmt.Sprintf("api_docs=%d", result.Summary.RiskTagStats["swagger_exposed"]))
	}
	if result.Summary.FailedRequests > 0 {
		items = append(items, fmt.Sprintf("request_failures=%d", result.Summary.FailedRequests))
	}
	return items
}

func sortAPIResultsByRisk(items []model.APIResult) []model.APIResult {
	out := append([]model.APIResult(nil), items...)
	sort.SliceStable(out, func(i, j int) bool {
		leftLevel := riskLevelRank(out[i].RiskLevel)
		rightLevel := riskLevelRank(out[j].RiskLevel)
		if leftLevel != rightLevel {
			return leftLevel > rightLevel
		}
		if out[i].RiskScore != out[j].RiskScore {
			return out[i].RiskScore > out[j].RiskScore
		}
		if out[i].StatusCode != out[j].StatusCode {
			return out[i].StatusCode > out[j].StatusCode
		}
		return out[i].APIURL < out[j].APIURL
	})
	return out
}

func groupRowsByRisk(rows []model.ExportRow) map[string][]model.ExportRow {
	groups := make(map[string][]model.ExportRow, 5)
	for _, row := range rows {
		level := row.RiskLevel
		if level == "" {
			level = "info"
		}
		groups[level] = append(groups[level], row)
	}
	return groups
}

func riskLevelRank(level string) int {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "critical":
		return 5
	case "high":
		return 4
	case "medium":
		return 3
	case "low":
		return 2
	default:
		return 1
	}
}

func levelBadge(level string, score int) string {
	level = strings.ToLower(strings.TrimSpace(level))
	if level == "" {
		level = "info"
	}
	return fmt.Sprintf("[%s|%d]", strings.ToUpper(level), score)
}

func blankDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}
