package main

import (
	"context"

	"github.com/openela/mothership/worker_client/state/system_state"
	"github.com/pkg/errors"
)

func createState(ctx context.Context, cfg Config) (*system_state.State, error) {
	storage, err := CreateStorage(cfg.S3)
	if err != nil {
		return nil, err
	}
	args.Storage = storage

	systemState, err := system_state.New(&args)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create system state")
	}

	return systemState, err
}
