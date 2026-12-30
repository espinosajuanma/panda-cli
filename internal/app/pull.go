package app

import (
	"context"
	"io"

	"github.com/jmespinosa-slingr/panda-cli/internal/config"
	"github.com/jmespinosa-slingr/panda-cli/internal/solutions"
	syncpkg "github.com/jmespinosa-slingr/panda-cli/internal/sync"
	"github.com/jmespinosa-slingr/panda-cli/internal/workspace"
)

func pull(ctx context.Context, client *solutions.Client, ws *workspace.Workspace, project *config.Project, out io.Writer) error {
	return syncpkg.Pull(ctx, client, ws, project, out)
}

func writeProjectMembers(ws *workspace.Workspace, members []map[string]any) error {
	return syncpkg.WriteProjectMembers(ws, members)
}
