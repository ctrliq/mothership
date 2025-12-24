package srpm

import (
	"io"
	"os"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/pkg/errors"
	"github.com/sassoftware/go-rpmutils"
)

type State struct {
	// tempDir is the temporary directory where the SRPM is extracted to.
	tempDir string

	// rpm is the SRPM.
	rpm *rpmutils.Rpm

	// authorName is the name of the author of the commit.
	authorName string

	// authorEmail is the email of the author of the commit.
	authorEmail string

	// lookasideBlobs is a map of blob names to their SHA256 hashes.
	lookasideBlobs map[string]string

	// tag is the tag name
	tag string
}

// FromFile creates a new State from an SRPM file.
// The SRPM file is extracted to a temporary directory.
func FromFile(path string, rolling bool, keys ...*openpgp.Entity) (*State, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.Wrap(err, "failed to open file")
	}
	defer f.Close()

	// If keys is not empty, then verify the RPM signature.
	if len(keys) > 0 {
		_, _, err := rpmutils.Verify(f, keys)
		if err != nil {
			return nil, errors.Wrap(err, "failed to verify RPM")
		}

		// After verifying the RPM, seek back to the start of the file.
		_, err = f.Seek(0, io.SeekStart)
		if err != nil {
			return nil, errors.Wrap(err, "failed to seek to start of file")
		}
	}

	rpm, err := rpmutils.ReadRpm(f)
	if err != nil {
		return nil, errors.Wrap(err, "failed to read RPM")
	}

	state := &State{
		rpm:            rpm,
		authorName:     "Mship Bot",
		authorEmail:    "no-reply+mshipbot@openela.org",
		lookasideBlobs: make(map[string]string),
	}

	// Create a temporary directory.
	state.tempDir, err = os.MkdirTemp("", "srpm_import-*")
	if err != nil {
		return nil, errors.Wrap(err, "failed to create temporary directory")
	}

	// Extract the SRPM.
	err = rpm.ExpandPayload(state.tempDir)
	if err != nil {
		return nil, errors.Wrap(err, "failed to extract SRPM")
	}

	return state, nil
}
