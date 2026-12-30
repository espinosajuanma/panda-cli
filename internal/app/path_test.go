package app

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/jmespinosa-slingr/panda-cli/internal/config"
	"github.com/jmespinosa-slingr/panda-cli/internal/workspace"
)

func TestPathPrintsActiveWorkspacePathWithoutCreatingIt(t *testing.T) {
	setTestConfigHome(t)
	if err := (&config.Config{
		APIURL:  config.DefaultAPIURL,
		Project: &config.Project{ID: "project-1", Name: "Example Project"},
	}).Save(); err != nil {
		t.Fatal(err)
	}

	expected, err := workspace.WorkspacePath("Example Project")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := Run([]string{"path"}, strings.NewReader(""), &output, &output); err != nil {
		t.Fatal(err)
	}
	if output.String() != expected+"\n" {
		t.Fatalf("path output = %q, want %q", output.String(), expected+"\n")
	}
	if _, err := os.Stat(expected); !os.IsNotExist(err) {
		t.Fatalf("path command unexpectedly created workspace: %v", err)
	}
}
