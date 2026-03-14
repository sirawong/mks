package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/fatih/color"
)

// Colors
var (
	green  = lipgloss.Color("#04B575")
	red    = lipgloss.Color("#FF4672")
	yellow = lipgloss.Color("#FFD700")
	blue   = lipgloss.Color("#00BFFF")
	gray   = lipgloss.Color("#888888")
)

// Box styles
var (
	successBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(green).
			Padding(0, 1).
			Bold(true)

	errorBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(red).
			Padding(0, 1).
			Bold(true)

	warningBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(yellow).
			Padding(0, 1).
			Bold(true)

	infoBox = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(blue).
		Padding(0, 1)

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1)
)

// Diff colors (using fatih/color for inline coloring)
var (
	diffAdded   = color.New(color.FgGreen)
	diffRemoved = color.New(color.FgRed)
	diffHeader  = color.New(color.FgCyan, color.Bold)
)

// File operation indicators
var (
	iconCreated = lipgloss.NewStyle().Foreground(green).Render("+")
	iconUpdated = lipgloss.NewStyle().Foreground(yellow).Render("~")
	iconSkipped = lipgloss.NewStyle().Foreground(gray).Render("-")
	iconFailed  = lipgloss.NewStyle().Foreground(red).Render("x")
)

// PrintSuccess prints a green-bordered success banner.
func PrintSuccess(msg string) {
	header := headerStyle.Foreground(green).Render("Success!")
	content := fmt.Sprintf("%s\n%s", header, msg)
	fmt.Fprintln(os.Stderr, successBox.Render(content))
}

// PrintError prints a red-bordered error callout.
func PrintError(msg string) {
	header := headerStyle.Foreground(red).Render("Error!")
	content := fmt.Sprintf("%s\n%s", header, msg)
	fmt.Fprintln(os.Stderr, errorBox.Render(content))
}

// PrintWarning prints a yellow-bordered warning callout.
func PrintWarning(msg string) {
	header := headerStyle.Foreground(yellow).Render("Warning")
	content := fmt.Sprintf("%s\n%s", header, msg)
	fmt.Fprintln(os.Stderr, warningBox.Render(content))
}

// PrintInfo prints a blue-bordered info box.
func PrintInfo(msg string) {
	header := headerStyle.Foreground(blue).Render("Info")
	content := fmt.Sprintf("%s\n%s", header, msg)
	fmt.Fprintln(os.Stderr, infoBox.Render(content))
}

// PrintDiff prints a unified diff with colored output.
func PrintDiff(filename, diff string) {
	if diff == "" {
		return
	}
	diffHeader.Fprintf(os.Stderr, "--- %s\n", filename)
	for line := range strings.SplitSeq(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "+"):
			diffAdded.Fprintln(os.Stderr, line)
		case strings.HasPrefix(line, "-"):
			diffRemoved.Fprintln(os.Stderr, line)
		case strings.HasPrefix(line, "@@"):
			diffHeader.Fprintln(os.Stderr, line)
		default:
			fmt.Fprintln(os.Stderr, line)
		}
	}
	fmt.Fprintln(os.Stderr)
}

// FileResult represents the outcome of a single file operation.
type FileResult struct {
	Path   string
	Status FileStatus
}

// FileStatus indicates what happened to a file during sync.
type FileStatus int

const (
	StatusCreated FileStatus = iota
	StatusUpdated
	StatusSkipped
	StatusFailed
)

// treeNode represents a node in the file tree.
type treeNode struct {
	name     string
	children []*treeNode
	result   *FileResult // nil for directories
}

func buildTree(results []FileResult) *treeNode {
	root := &treeNode{name: "."}
	for i := range results {
		r := &results[i]
		parts := strings.Split(filepath.ToSlash(r.Path), "/")
		current := root
		for j, part := range parts {
			found := false
			for _, child := range current.children {
				if child.name == part {
					current = child
					found = true
					break
				}
			}
			if !found {
				node := &treeNode{name: part}
				if j == len(parts)-1 {
					node.result = r
				}
				current.children = append(current.children, node)
				current = node
			}
		}
	}
	return root
}

func renderTree(node *treeNode, prefix string, isLast bool) []string {
	var lines []string

	connector := "├── "
	childPrefix := "│   "
	if isLast {
		connector = "└── "
		childPrefix = "    "
	}

	if node.result != nil {
		var icon string
		switch node.result.Status {
		case StatusCreated:
			icon = iconCreated
		case StatusUpdated:
			icon = iconUpdated
		case StatusSkipped:
			icon = iconSkipped
		case StatusFailed:
			icon = iconFailed
		}
		lines = append(lines, fmt.Sprintf("%s%s%s %s", prefix, connector, icon, node.name))
	} else if prefix != "" {
		dirStyle := lipgloss.NewStyle().Bold(true).Foreground(blue)
		lines = append(lines, fmt.Sprintf("%s%s%s", prefix, connector, dirStyle.Render(node.name+"/")))
	}

	// Sort children: directories first, then files
	sort.Slice(node.children, func(i, j int) bool {
		iIsDir := node.children[i].result == nil
		jIsDir := node.children[j].result == nil
		if iIsDir != jIsDir {
			return iIsDir
		}
		return node.children[i].name < node.children[j].name
	})

	newPrefix := prefix
	if prefix != "" {
		newPrefix = prefix + childPrefix
	}

	for i, child := range node.children {
		childIsLast := i == len(node.children)-1
		childLines := renderTree(child, newPrefix, childIsLast)
		lines = append(lines, childLines...)
	}

	return lines
}

// PrintSyncSummary prints a tree view of all file operations with a summary.
func PrintSyncSummary(results []FileResult) {
	var created, updated, skipped, failed int

	for _, r := range results {
		switch r.Status {
		case StatusCreated:
			created++
		case StatusUpdated:
			updated++
		case StatusSkipped:
			skipped++
		case StatusFailed:
			failed++
		}
	}

	tree := buildTree(results)

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(green)
	fmt.Fprintln(os.Stderr, headerStyle.Render("File tree:"))

	for i, child := range tree.children {
		isLast := i == len(tree.children)-1
		for _, line := range renderTree(child, "", isLast) {
			fmt.Fprintln(os.Stderr, line)
		}
	}

	fmt.Fprintln(os.Stderr)

	legend := fmt.Sprintf("  %s created  %s updated  %s skipped  %s failed",
		iconCreated, iconUpdated, iconSkipped, iconFailed)
	fmt.Fprintln(os.Stderr, lipgloss.NewStyle().Foreground(gray).Render(legend))
	fmt.Fprintln(os.Stderr)

	summary := fmt.Sprintf("Created: %d | Updated: %d | Skipped: %d | Failed: %d",
		created, updated, skipped, failed)

	if failed > 0 {
		PrintError(summary)
	} else {
		PrintSuccess(summary)
	}
}

// PrintBanner prints a styled version banner in a centered bordered box.
func PrintBanner(version, commit, date string) {
	nameStyle := lipgloss.NewStyle().Bold(true).Foreground(green)
	verStyle := lipgloss.NewStyle().Bold(true).Foreground(blue)
	detailStyle := lipgloss.NewStyle().Foreground(gray)

	title := fmt.Sprintf("%s %s", nameStyle.Render("mks"), verStyle.Render(version))

	var details []string
	if commit != "" && commit != "none" {
		details = append(details, "commit "+commit)
	}
	if date != "" && date != "unknown" {
		details = append(details, "built "+date)
	}

	var lines []string
	lines = append(lines, title)
	if len(details) > 0 {
		lines = append(lines, detailStyle.Render(strings.Join(details, "  ")))
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(blue).
		Padding(0, 2).
		Align(lipgloss.Center)

	fmt.Fprintln(os.Stderr, box.Render(strings.Join(lines, "\n")))
}

// PrintBannerWithUpdate prints the banner with an update notice inside.
func PrintBannerWithUpdate(version, commit, date, latestVersion string) {
	nameStyle := lipgloss.NewStyle().Bold(true).Foreground(green)
	verStyle := lipgloss.NewStyle().Bold(true).Foreground(blue)
	detailStyle := lipgloss.NewStyle().Foreground(gray)
	updateStyle := lipgloss.NewStyle().Bold(true).Foreground(yellow)

	title := fmt.Sprintf("%s %s", nameStyle.Render("mks"), verStyle.Render(version))

	var details []string
	if commit != "" && commit != "none" {
		details = append(details, "commit "+commit)
	}
	if date != "" && date != "unknown" {
		details = append(details, "built "+date)
	}

	var lines []string
	lines = append(lines, title)
	if len(details) > 0 {
		lines = append(lines, detailStyle.Render(strings.Join(details, "  ")))
	}
	lines = append(lines, updateStyle.Render(fmt.Sprintf("Update available: %s", latestVersion)))
	lines = append(lines, detailStyle.Render("Run: make mks-update"))

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(yellow).
		Padding(0, 2).
		Align(lipgloss.Center)

	fmt.Fprintln(os.Stderr, box.Render(strings.Join(lines, "\n")))
}

// DepInfo holds a missing dependency for display.
type DepInfo struct {
	Label      string
	InstallURL string
}

// PrintMissingDeps prints a styled warning listing missing dependencies with install links.
func PrintMissingDeps(deps []DepInfo) {
	if len(deps) == 0 {
		return
	}

	nameStyle := lipgloss.NewStyle().Bold(true).Foreground(yellow)
	urlStyle := lipgloss.NewStyle().Foreground(blue).Underline(true)

	var lines []string
	for _, d := range deps {
		lines = append(lines, fmt.Sprintf("  %s  %s  %s",
			lipgloss.NewStyle().Foreground(red).Render("x"),
			nameStyle.Render(d.Label),
			urlStyle.Render(d.InstallURL),
		))
	}

	header := headerStyle.Foreground(yellow).Render("Missing dependencies")
	content := header + "\n" + strings.Join(lines, "\n")
	fmt.Fprintln(os.Stderr, warningBox.Render(content))
}

// PrintVerbose prints a message only when verbose mode is on.
func PrintVerbose(verbose bool, format string, args ...any) {
	if verbose {
		msg := fmt.Sprintf(format, args...)
		fmt.Fprintln(os.Stderr, lipgloss.NewStyle().Foreground(gray).Render(msg))
	}
}
