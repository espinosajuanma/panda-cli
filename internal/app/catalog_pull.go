package app

import (
	"context"
	"io"

	"github.com/jmespinosa-slingr/panda-cli/internal/config"
	"github.com/jmespinosa-slingr/panda-cli/internal/solutions"
	syncpkg "github.com/jmespinosa-slingr/panda-cli/internal/sync"
	"github.com/jmespinosa-slingr/panda-cli/internal/workspace"
)

func projectCatalogDiff(ws *workspace.Workspace) ([]diffCatalogChange, int, int, error) {
	changes, labelChanges, packageChanges, err := syncpkg.CatalogDiff(ws)
	if err != nil {
		return nil, 0, 0, err
	}
	result := make([]diffCatalogChange, 0, len(changes))
	for _, change := range changes {
		result = append(result, diffCatalogChange{Kind: change.Kind, Action: change.Action, Name: change.Name, Fields: change.Fields})
	}
	return result, labelChanges, packageChanges, nil
}

func pullProjectCatalogs(ctx context.Context, client *solutions.Client, ws *workspace.Workspace, project *config.Project, out io.Writer) (int, error) {
	return syncpkg.PullProjectCatalogs(ctx, client, ws, project, out)
}
