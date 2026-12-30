package review

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/taskdialog"
)

// Buttons a page can carry besides Cancel or Close.
const (
	ButtonClean   = 101
	ButtonDetails = 102
)

const maxLines = 5

// reasonCancelled is the reason engine.Clean gives items it did not reach.
const reasonCancelled = "cancelled"

var detailsButton = taskdialog.Button{ID: ButtonDetails, Text: "Details"}

// MessagePage only says something and closes.
func MessagePage(heading, body string) taskdialog.Page {
	return taskdialog.Page{Heading: heading, Body: body, Dismiss: taskdialog.ButtonClose}
}

// ScanningPage is shown while the folder is being scanned.
func ScanningPage(folder string) taskdialog.Page {
	return taskdialog.Page{
		Heading:  fmt.Sprintf("Scanning %s…", quoted(folder)),
		Dismiss:  taskdialog.ButtonCancel,
		Progress: taskdialog.Marquee,
	}
}

// ReviewPage shows what would be cleaned and asks.
func ReviewPage(s Scan, deep bool) taskdialog.Page {
	plan := s.Plan(deep)
	page := taskdialog.Page{Dismiss: taskdialog.ButtonCancel, Checked: deep}
	offersDeep := s.Plan(true).Total > s.Plan(false).Total
	if offersDeep {
		page.Checkbox = "Include builds and binaries (deep)"
	}

	sections := make([]string, 0, 3)
	switch {
	case len(plan.Items) > 0:
		page.Heading = fmt.Sprintf("Clean %s from %s?", engine.FormatBytes(plan.Total), quoted(s.Folder))
		clean := taskdialog.Button{ID: ButtonClean, Text: "Move to Recycle Bin"}
		sections = append(sections, planLines(plan))
		if len(plan.Active) > 0 {
			clean.Text = "Clean anyway"
			page.Warning = true
			sections = append(sections, activeLines(plan))
		}
		page.Buttons = append(page.Buttons, clean)
	case offersDeep:
		page.Heading = "Nothing safe to clean in " + quoted(s.Folder)
		sections = append(sections, "Tick the box to include builds and binaries.")
	case len(s.Unverified) > 0:
		page.Heading = "Could not check " + quoted(s.Folder)
		page.Dismiss = taskdialog.ButtonClose
	default:
		page.Heading = "Nothing to clean in " + quoted(s.Folder)
		page.Dismiss = taskdialog.ButtonClose
	}
	if len(s.Unverified) > 0 {
		sections = append(sections, unverifiedLines(s.Unverified))
	}
	page.Buttons = append(page.Buttons, detailsButton)
	page.Body = strings.Join(sections, "\n\n")
	return page
}

// CleaningPage is shown while items are being moved.
func CleaningPage() taskdialog.Page {
	return taskdialog.Page{Heading: "Cleaning…", Body: "Starting…", Dismiss: taskdialog.ButtonCancel, Progress: taskdialog.Bar}
}

func progressText(done, total int, name string) string {
	return fmt.Sprintf("Moving %s (%d of %d)", name, done+1, total)
}

// ResultPage reports what happened.
func ResultPage(folder string, res engine.CleanResult, cancelled bool) taskdialog.Page {
	heading := "Nothing was cleaned"
	var sections []string
	if res.CleanedCount > 0 {
		heading = "Cleaned " + engine.FormatBytes(res.FreedSpace)
		sections = append(sections, "The space comes back when you empty the Recycle Bin.")
	}
	if cancelled {
		heading = "Stopped. " + heading
	}

	var problems []string
	for _, item := range res.Items {
		name := relativeName(folder, item.Item.Artifact.Path)
		switch {
		case item.Status == engine.StatusFailed:
			problems = append(problems, fmt.Sprintf("Failed %s: %s", name, item.Reason))
		case item.Status == engine.StatusBlocked && item.Reason != reasonCancelled:
			problems = append(problems, fmt.Sprintf("Skipped %s: %s", name, item.Reason))
		}
	}
	if len(problems) > 0 {
		sections = append(sections, shortList(problems))
	}
	return MessagePage(heading, strings.Join(sections, "\n\n"))
}

// planLines lists items for a single project, and projects otherwise.
func planLines(p Plan) string {
	var lines []string
	add := func(name string, size int64) {
		lines = append(lines, fmt.Sprintf("%s – %s", name, engine.FormatBytes(size)))
	}
	if len(p.Projects) == 1 {
		for _, item := range p.Items {
			add(relativeName(p.Folder, item.Artifact.Path), item.Artifact.Size)
		}
	} else {
		names := engine.BuildDisplayNames(p.Projects, []string{p.Folder})
		for _, project := range p.Projects {
			add(names[project.Path], project.TotalSize)
		}
	}
	return shortList(lines)
}

func activeLines(p Plan) string {
	names := engine.BuildDisplayNames(p.Projects, []string{p.Folder})
	var lines []string
	for _, project := range p.Projects {
		active := p.Active[project.Path]
		if len(active) == 0 {
			continue
		}
		var programs []string
		for _, proc := range active {
			if !slices.Contains(programs, proc.Name) {
				programs = append(programs, proc.Name)
			}
		}
		where := names[project.Path]
		if len(p.Projects) == 1 {
			where = "this folder"
		}
		lines = append(lines, fmt.Sprintf("! %s running in %s", subject(programs), where))
	}
	return shortList(lines)
}

// subject turns program names into "a is", "a and b are" or "a and 3 others are".
func subject(names []string) string {
	switch len(names) {
	case 1:
		return names[0] + " is"
	case 2:
		return names[0] + " and " + names[1] + " are"
	default:
		return fmt.Sprintf("%s and %d others are", names[0], len(names)-1)
	}
}

func unverifiedLines(repos []string) string {
	var lines []string
	for _, repo := range repos {
		lines = append(lines, fmt.Sprintf(
			`Git could not check %s, so Kessler left it alone. Run "git status" there to see why.`, filepath.Base(repo)))
	}
	return shortList(lines)
}

func shortList(lines []string) string {
	if extra := len(lines) - maxLines; extra > 0 {
		lines = append(slices.Clone(lines[:maxLines]), fmt.Sprintf("and %d more", extra))
	}
	return strings.Join(lines, "\n")
}

func quoted(folder string) string { return `"` + filepath.Base(folder) + `"` }
