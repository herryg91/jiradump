package dumper

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	jira "github.com/andygrunwald/go-jira"
	"github.com/herryg91/jiradump/internal/config"
	"github.com/herryg91/jiradump/internal/markdown"
)

var trailingNumber = regexp.MustCompile(`\d+$`)

type boardResponse struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // "scrum" or "kanban"
}

type sprintListResponse struct {
	Values []struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		State string `json:"state"` // "active", "closed", "future"
	} `json:"values"`
}

type issuePageResponse struct {
	StartAt    int          `json:"startAt"`
	MaxResults int          `json:"maxResults"`
	Total      int          `json:"total"`
	Issues     []jira.Issue `json:"issues"`
}

type Dumper struct {
	client *jira.Client
}

func New(cfg *config.Config) (*Dumper, error) {
	tp := jira.BasicAuthTransport{
		Username: cfg.Email,
		Password: cfg.APIToken,
	}
	client, err := jira.NewClient(tp.Client(), cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	return &Dumper{client: client}, nil
}

func (d *Dumper) Dump(project string, boardID int, outputDir string, notDone bool, excludeStatuses []string) error {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	boardType, boardName, err := d.fetchBoardType(boardID)
	if err != nil {
		return fmt.Errorf("fetch board info: %w", err)
	}
	log.Printf("Board %d (%q) detected type: %q", boardID, boardName, boardType)

	var issues []jira.Issue
	var outputFile string

	switch boardType {
	case "scrum":
		sprintID, sprintName, err := d.fetchActiveSprintID(boardID)
		if err != nil {
			return fmt.Errorf("fetch active sprint: %w", err)
		}
		log.Printf("Active sprint: [%d] %s", sprintID, sprintName)
		issues, err = d.fetchSprintIssues(sprintID, excludeStatuses)
		if err != nil {
			return fmt.Errorf("fetch sprint issues: %w", err)
		}
		date := time.Now().Format("2006-01-02")
		outputFile = filepath.Join(outputDir,
			fmt.Sprintf("[%s] %s - %d (sprint%s).md", date, project, boardID, sprintNumber(sprintName)))
	default:
		log.Printf("Using kanban/all-issues path (board type %q)", boardType)
		issues, err = d.fetchAllBoardIssues(boardID)
		if err != nil {
			return fmt.Errorf("fetch board issues: %w", err)
		}
		date := time.Now().Format("2006-01-02")
		outputFile = filepath.Join(outputDir,
			fmt.Sprintf("[%s] %s - %d.md", date, project, boardID))
	}

	log.Printf("Found %d issues from API", len(issues))

	// Build a set of all issue keys so we can detect orphan sub-tasks
	// (sub-tasks whose parent is not in the sprint are skipped because they
	// don't appear as standalone cards on the board).
	sprintKeys := make(map[string]struct{}, len(issues))
	for _, issue := range issues {
		sprintKeys[issue.Key] = struct{}{}
	}

	var sb strings.Builder
	written, skipped := 0, 0

	for _, issue := range issues {
		if issue.Fields.Project.Key != project {
			continue
		}

		if issue.Fields.Type.Subtask && issue.Fields.Parent != nil {
			if _, parentInSprint := sprintKeys[issue.Fields.Parent.Key]; !parentInSprint {
				skipped++
				continue
			}
		}

		if notDone && issue.Fields.Status.StatusCategory.Key == "done" {
			skipped++
			continue
		}

		full, _, err := d.client.Issue.Get(issue.Key, &jira.GetQueryOptions{
			Expand: "comments",
		})
		if err != nil {
			log.Printf("Warning: skipping %s: %v", issue.Key, err)
			continue
		}

		if written > 0 {
			sb.WriteString("\n\n---\n\n")
		}
		sb.WriteString(markdown.Render(full))
		log.Printf("  + %s", issue.Key)
		written++
	}

	if err := os.WriteFile(outputFile, []byte(sb.String()), 0644); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	log.Printf("Written %d issue(s) -> %s", written, outputFile)
	if skipped > 0 {
		log.Printf("Skipped %d issue(s) (orphan subtasks or excluded status)", skipped)
	}

	return nil
}

// sprintNumber extracts the trailing number from a sprint name like
// "Lending Sprint 37" → "37". Falls back to a sanitized slug if no number found.
func sprintNumber(sprintName string) string {
	if n := trailingNumber.FindString(sprintName); n != "" {
		return n
	}
	return strings.ToLower(strings.Join(strings.Fields(sprintName), "-"))
}

func (d *Dumper) fetchBoardType(boardID int) (boardType, boardName string, err error) {
	url := fmt.Sprintf("/rest/agile/1.0/board/%d", boardID)
	req, err := d.client.NewRequest("GET", url, nil)
	if err != nil {
		return "", "", err
	}
	var result boardResponse
	if _, err := d.client.Do(req, &result); err != nil {
		return "", "", err
	}
	return result.Type, result.Name, nil
}

func (d *Dumper) fetchActiveSprintID(boardID int) (sprintID int, sprintName string, err error) {
	url := fmt.Sprintf("/rest/agile/1.0/board/%d/sprint?state=active", boardID)
	req, err := d.client.NewRequest("GET", url, nil)
	if err != nil {
		return 0, "", err
	}
	var result sprintListResponse
	if _, err := d.client.Do(req, &result); err != nil {
		return 0, "", err
	}
	if len(result.Values) == 0 {
		return 0, "", fmt.Errorf("no active sprint found for board %d", boardID)
	}
	s := result.Values[0]
	return s.ID, s.Name, nil
}

// fetchSprintIssues fetches issues from the sprint endpoint. An optional
// excludeStatuses list is injected as a JQL "status NOT IN (...)" clause so
// that stale statuses (e.g. "Rejected/Dropped", "Done/Proofing") are excluded
// at the API level before any further in-code filtering.
func (d *Dumper) fetchSprintIssues(sprintID int, excludeStatuses []string) ([]jira.Issue, error) {
	var all []jira.Issue
	startAt := 0
	const maxResults = 50

	jql := ""
	if len(excludeStatuses) > 0 {
		quoted := make([]string, len(excludeStatuses))
		for i, s := range excludeStatuses {
			quoted[i] = fmt.Sprintf("%q", s)
		}
		jql = fmt.Sprintf("status NOT IN (%s)", strings.Join(quoted, ","))
		log.Printf("Sprint JQL filter: %s", jql)
	}

	for {
		base := fmt.Sprintf("/rest/agile/1.0/sprint/%d/issue?startAt=%d&maxResults=%d",
			sprintID, startAt, maxResults)
		if jql != "" {
			base += "&jql=" + url.QueryEscape(jql)
		}
		req, err := d.client.NewRequest("GET", base, nil)
		if err != nil {
			return nil, err
		}
		var result issuePageResponse
		if _, err := d.client.Do(req, &result); err != nil {
			return nil, err
		}
		all = append(all, result.Issues...)
		if len(result.Issues) < maxResults || startAt+maxResults >= result.Total {
			break
		}
		startAt += maxResults
	}

	return all, nil
}

func (d *Dumper) fetchAllBoardIssues(boardID int) ([]jira.Issue, error) {
	var all []jira.Issue
	startAt := 0
	const maxResults = 50

	for {
		url := fmt.Sprintf("/rest/agile/1.0/board/%d/issue?startAt=%d&maxResults=%d", boardID, startAt, maxResults)
		req, err := d.client.NewRequest("GET", url, nil)
		if err != nil {
			return nil, err
		}
		var result issuePageResponse
		if _, err := d.client.Do(req, &result); err != nil {
			return nil, err
		}
		all = append(all, result.Issues...)
		if len(result.Issues) < maxResults || startAt+maxResults >= result.Total {
			break
		}
		startAt += maxResults
	}

	return all, nil
}
