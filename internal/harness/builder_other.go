//go:build !linux

package harness

import (
	"errors"
	"os"
)

func openArtifactFile(*os.Root, string) (*os.File, error) {
	return nil, errors.New("native builder requires Linux")
}
