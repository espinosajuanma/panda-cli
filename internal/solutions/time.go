package solutions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

const timeTrackingListFields = "id,label,version,project,task,ticket,person,date,role,timeSpent,notes"
const choiceListFields = "id,label,number,title,type,status,project"

func (c *Client) ListTimeEntries(ctx context.Context, query url.Values) ([]map[string]any, error) {
	params := cloneValues(query)
	defaultQuery(params)
	if params.Get("_fields") == "" {
		params.Set("_fields", timeTrackingListFields)
	}
	return c.listRecords(ctx, "/data/timeTracking", params)
}

func (c *Client) GetTimeEntry(ctx context.Context, id string) (map[string]any, error) {
	var entry map[string]any
	err := c.request(ctx, http.MethodGet, "/data/timeTracking/"+url.PathEscape(id), nil, &entry)
	return entry, err
}

func (c *Client) LogTime(ctx context.Context, payload map[string]any) (map[string]any, error) {
	var entry map[string]any
	err := c.request(ctx, http.MethodPut, "/data/timeTracking/logTime", payload, &entry)
	return entry, err
}

func (c *Client) UpdateTimeEntry(ctx context.Context, id string, payload map[string]any) (map[string]any, error) {
	var entry map[string]any
	err := c.request(ctx, http.MethodPut, "/data/timeTracking/"+url.PathEscape(id), payload, &entry)
	return entry, err
}

func (c *Client) DeleteTimeEntry(ctx context.Context, id string) error {
	return c.request(ctx, http.MethodDelete, "/data/timeTracking/"+url.PathEscape(id), nil, nil)
}

func (c *Client) ListProjects(ctx context.Context) ([]map[string]any, error) {
	return c.listRecords(ctx, "/data/projects", url.Values{
		"_fields":    []string{"id,name,label"},
		"_size":      []string{maxProjectPageSize},
		"_sortField": []string{"name"},
		"_sortType":  []string{"asc"},
	})
}

func (c *Client) ListTaskChoices(ctx context.Context, projectID string) ([]map[string]any, error) {
	return c.listRecords(ctx, "/data/dev.tasks", url.Values{
		"project.id": []string{projectID},
		"_fields":    []string{choiceListFields + ",assignees"},
		"_size":      []string{maxProjectPageSize},
	})
}

func (c *Client) ListSupportTickets(ctx context.Context, projectID string) ([]map[string]any, error) {
	return c.listRecords(ctx, "/data/support.tickets", url.Values{
		"project":    []string{projectID},
		"_fields":    []string{choiceListFields + ",assignee"},
		"_size":      []string{maxProjectPageSize},
		"_sortField": []string{"draftTimestamp"},
		"_sortType":  []string{"desc"},
	})
}

func (c *Client) listRecords(ctx context.Context, endpoint string, query url.Values) ([]map[string]any, error) {
	items, err := c.list(ctx, endpoint, query)
	if err != nil {
		return nil, err
	}
	records := make([]map[string]any, 0, len(items))
	for _, item := range items {
		var record map[string]any
		if err := json.Unmarshal(item, &record); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

func cloneValues(values url.Values) url.Values {
	clone := make(url.Values, len(values))
	for key, items := range values {
		clone[key] = append([]string(nil), items...)
	}
	return clone
}

func defaultQuery(values url.Values) {
	if values.Get("_size") == "" {
		values.Set("_size", maxProjectPageSize)
	}
}
